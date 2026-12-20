package projects

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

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
		if err := rocky.Sync(r.Context(), store, true); err != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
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

func RockyReview(w http.ResponseWriter, r *http.Request) {
	project := helpers.GetFromContext(r, "project").(db.Project)
	perms := helpers.GetFromContext(r, "permissions").(db.ProjectUserPermission)
	if !helpers.UserFromContext(r).Admin && perms&db.CanReadProject == 0 {
		helpers.RecordDenied(r, "read_project", project.ID)
		w.WriteHeader(http.StatusForbidden)
		return
	}
	var body struct {
		Confirm bool   `json:"confirm"`
		Digest  string `json:"digest"`
	}
	if !helpers.Bind(w, r, &body) {
		return
	}
	if !body.Confirm {
		w.WriteHeader(http.StatusBadRequest)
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
