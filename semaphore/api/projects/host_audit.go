package projects

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/semaphoreui/semaphore/api/helpers"
	"github.com/semaphoreui/semaphore/db"
)

func HostAuditList(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	project := helpers.GetFromContext(r, "project").(db.Project)
	q := r.URL.Query()
	invalid := false
	number := func(key string, bits int) int64 {
		if q.Get(key) == "" {
			return 0
		}
		v, err := strconv.ParseInt(q.Get(key), 10, bits)
		if err != nil || v < 0 {
			invalid = true
		}
		return v
	}
	f := db.HostAuditFilter{
		Search:   strings.TrimSpace(q.Get("q")),
		Instance: q.Get("instance"),
		Outcome:  q.Get("outcome"),
		TaskID:   int(number("task", 32)),
		Offset:   int(number("offset", 32)),
		From:     number("from", 64),
		Until:    number("until", 64),
	}
	if invalid || len(f.Search) > 512 || len(f.Instance) > 255 || len(f.Outcome) > 20 || f.Until > 0 && f.From >= f.Until {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	page, err := helpers.Store(r).ListHostAudit(project.ID, f)
	if err != nil {
		helpers.WriteError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, page)
}

func HostAuditDetail(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	project := helpers.GetFromContext(r, "project").(db.Project)
	task, ok := helpers.GetIntParamOrAbort("run_id", w, r)
	if !ok {
		return
	}
	index, ok := helpers.GetIntParamOrAbort("host_index", w, r)
	if !ok {
		return
	}
	item, err := helpers.Store(r).GetHostAudit(project.ID, task, index)
	if err != nil {
		helpers.WriteError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, item)
}
