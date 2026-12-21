package projects

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/mux"
	"github.com/semaphoreui/semaphore/api/helpers"
	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/services/rocky"
)

func RockyCatalog(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	store := helpers.Store(r)
	q := r.URL.Query()
	f := db.RockyFilter{Search: strings.TrimSpace(q.Get("q")), Severity: q.Get("severity")}
	for k, v := range map[string]*int{"major": &f.Major, "offset": &f.Offset} {
		if q.Get(k) == "" {
			continue
		}
		value, err := strconv.ParseUint(q.Get(k), 10, 31)
		if err != nil {
			w.WriteHeader(400)
			return
		}
		*v = int(value)
	}
	if len(f.Search) > 512 || len(f.Severity) > 20 {
		w.WriteHeader(400)
		return
	}
	if r.Method == http.MethodPost {
		if err := rocky.RequestSync(store); err != nil {
			helpers.WriteError(w, err)
			return
		}
	}
	if q.Get("status") == "1" {
		feed, err := store.GetRockyFeed()
		if err != nil {
			helpers.WriteError(w, err)
			return
		}
		helpers.WriteJSON(w, http.StatusOK, feed)
		return
	}
	page, err := store.ListRockyAdvisories(f)
	if err != nil {
		helpers.WriteError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, page)
}

func getRocky(w http.ResponseWriter, r *http.Request) (db.RockyAdvisory, bool) {
	w.Header().Set("Cache-Control", "no-store")
	major, ok := helpers.GetIntParamOrAbort("major", w, r)
	if !ok {
		return db.RockyAdvisory{}, false
	}
	a, err := helpers.Store(r).GetRockyAdvisory(mux.Vars(r)["advisory"], major)
	if err != nil {
		helpers.WriteError(w, err)
		return a, false
	}
	return a, true
}

func RockyDetail(w http.ResponseWriter, r *http.Request) {
	if a, ok := getRocky(w, r); ok {
		helpers.WriteJSON(w, http.StatusOK, a)
	}
}

func RockyReview(w http.ResponseWriter, r *http.Request) { rockyCheck(w, r, false) }
func RockyImpact(w http.ResponseWriter, r *http.Request) { rockyCheck(w, r, true) }

func rockyCheck(w http.ResponseWriter, r *http.Request, all bool) {
	w.Header().Set("Cache-Control", "no-store")
	project := helpers.GetFromContext(r, "project").(db.Project)
	perms := helpers.GetFromContext(r, "permissions").(db.ProjectUserPermission)
	if !helpers.UserFromContext(r).Admin && perms&db.CanReadProject == 0 {
		helpers.RecordDenied(r, "read_project", project.ID)
		w.WriteHeader(http.StatusForbidden)
		return
	}
	var body struct {
		Confirm   bool   `json:"confirm"`
		Digest    string `json:"digest"`
		Updated   *int64 `json:"updated"`
		Completed *int64 `json:"completed"`
	}
	if !helpers.Bind(w, r, &body) {
		return
	}
	if !body.Confirm {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if all {
		store := helpers.Store(r)
		feed, err := store.GetRockyFeed()
		if err != nil {
			helpers.WriteError(w, err)
			return
		}
		if feed.Running || feed.Updated == 0 || (body.Updated != nil && *body.Updated != feed.Updated) || (body.Completed != nil && *body.Completed != feed.Completed) {
			w.WriteHeader(http.StatusConflict)
			return
		}
		report, err := rocky.Impact(r.Context(), store, project.ID)
		report.FeedTime = feed.Updated
		if err != nil {
			helpers.WriteError(w, err)
			return
		}
		current, err := store.GetRockyFeed()
		if err == nil && current.Revision != feed.Revision {
			w.WriteHeader(http.StatusConflict)
			return
		}
		if err != nil {
			helpers.WriteError(w, err)
			return
		}
		helpers.EventLog(r, helpers.EventLogUpdate, helpers.EventLogItem{
			UserID: helpers.UserFromContext(r).ID, ProjectID: project.ID, ObjectType: db.EventProject, ObjectID: project.ID,
			Description: fmt.Sprintf("Compared Rocky security advisories with stored RPM inventories (%d hosts, %d matched advisories)", len(report.Rows), len(report.Groups)),
		})
		helpers.WriteJSON(w, http.StatusOK, report)
		return
	}
	a, ok := getRocky(w, r)
	if !ok {
		return
	}
	if body.Digest != a.Digest {
		w.WriteHeader(http.StatusConflict)
		return
	}
	report, err := rocky.Review(r.Context(), helpers.Store(r), project.ID, a)
	if err != nil {
		helpers.WriteError(w, err)
		return
	}
	helpers.EventLog(r, helpers.EventLogUpdate, helpers.EventLogItem{
		UserID: helpers.UserFromContext(r).ID, ProjectID: project.ID, ObjectType: db.EventProject, ObjectID: project.ID,
		Description: fmt.Sprintf("Reviewed stored RPM inventory for %s (Rocky %d), %d hosts", a.ID, a.Major, len(report.Rows)),
	})
	helpers.WriteJSON(w, http.StatusOK, report)
}

func RockyDaily(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	project := helpers.GetFromContext(r, "project").(db.Project)
	user := helpers.UserFromContext(r)
	perms := helpers.GetFromContext(r, "permissions").(db.ProjectUserPermission)
	const required = db.CanReadProject | db.CanManageProjectResources
	if !user.Admin && perms&required != required {
		helpers.RecordDenied(r, "manage_project_resources", project.ID)
		w.WriteHeader(http.StatusForbidden)
		return
	}
	store := helpers.Store(r)
	if r.URL.Query().Get("report") == "1" && r.Method == http.MethodGet {
		report, err := rocky.Saved(store, project.ID)
		if err != nil {
			helpers.WriteError(w, err)
			return
		}
		if report != nil {
			report.Pending = nil
		}
		helpers.WriteJSON(w, http.StatusOK, map[string]any{"report": report})
		return
	}
	row, err := store.GetRockyDaily(project.ID)
	if err != nil {
		helpers.WriteError(w, err)
		return
	}
	if r.Method == http.MethodPost {
		var body struct {
			Revision  *int   `json:"revision"`
			Action    string `json:"action"`
			Templates []int  `json:"templates"`
			Confirm   bool   `json:"confirm"`
		}
		if !helpers.Bind(w, r, &body) {
			return
		}
		if body.Revision == nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if *body.Revision != row.Revision {
			w.WriteHeader(http.StatusConflict)
			return
		}
		d, err := rocky.ParseDaily(row)
		if err != nil {
			helpers.WriteError(w, err)
			return
		}
		if d.Busy() {
			w.WriteHeader(http.StatusConflict)
			return
		}
		err = rocky.RequestRun(store, row, user.ID, body.Action, body.Templates, body.Confirm, time.Now())
		if err != nil {
			current, e := store.GetRockyDaily(project.ID)
			if e == nil && current.Revision != row.Revision {
				w.WriteHeader(http.StatusConflict)
				return
			}
			if errors.Is(err, db.ErrInvalidOperation) {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			helpers.WriteError(w, err)
			return
		}
		helpers.EventLog(r, helpers.EventLogUpdate, helpers.EventLogItem{
			UserID: user.ID, ProjectID: project.ID, ObjectType: db.EventProject, ObjectID: project.ID,
			Description: fmt.Sprintf("Requested manual Rocky run (%s), inspection templates %v", body.Action, body.Templates)})
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if r.Method == http.MethodPut {
		var body struct {
			Revision int `json:"revision"`
			rocky.Settings
		}
		if !helpers.Bind(w, r, &body) {
			return
		}
		if body.Revision != row.Revision {
			w.WriteHeader(http.StatusConflict)
			return
		}
		err = rocky.Configure(store, row, user.ID, body.Settings, time.Now())
		if errors.Is(err, db.ErrInvalidOperation) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if err != nil {
			helpers.WriteError(w, err)
			return
		}
		helpers.EventLog(r, helpers.EventLogUpdate, helpers.EventLogItem{UserID: user.ID, ProjectID: project.ID, ObjectType: db.EventProject, ObjectID: project.ID,
			Description: fmt.Sprintf("Updated daily Rocky schedule (UTC+8): %v, inspection templates %v", body.Timers, body.Templates)})
		row, err = store.GetRockyDaily(project.ID)
		if err != nil {
			helpers.WriteError(w, err)
			return
		}
	}
	d, err := rocky.ParseDaily(row)
	if err != nil {
		helpers.WriteError(w, err)
		return
	}
	d.Bindings = nil
	if d.Manual != nil {
		d.Manual.Bindings = nil
	}
	helpers.WriteJSON(w, http.StatusOK, map[string]any{"plan": d, "revision": row.Revision})
}
