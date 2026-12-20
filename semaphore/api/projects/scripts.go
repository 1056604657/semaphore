package projects

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/semaphoreui/semaphore/api/helpers"
	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/services/batch"
	"github.com/semaphoreui/semaphore/util"
)

func (c *TaskController) Scripts(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	project := helpers.GetFromContext(r, "project").(db.Project)
	user := helpers.UserFromContext(r)
	grant, enabled := batch.Scope(c.store, project.ID, user.ID)
	enabled = enabled && !util.Config.IsUseRemoteRunner()
	if r.Method == http.MethodGet {
		helpers.WriteJSON(w, http.StatusOK, map[string]any{"enabled": enabled, "template_id": grant.Template, "inventory_id": grant.Inventory})
		return
	}
	if !enabled {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	if strings.Split(r.Header.Get("Content-Type"), ";")[0] != "application/json" {
		w.WriteHeader(http.StatusUnsupportedMediaType)
		return
	}
	var req batch.Request
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512<<10))
	dec.DisallowUnknownFields()
	if dec.Decode(&req) != nil || dec.Decode(new(any)) != io.EOF {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if r.URL.Query().Get("check") == "1" {
		if len(req.Body) > 65536 || strings.TrimSpace(req.Body) == "" || strings.ContainsRune(req.Body, 0) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		helpers.WriteJSON(w, http.StatusOK, map[string]bool{"valid": batch.Syntax(r.Context(), req.Body)})
		return
	}
	task, err := req.Task(grant, user.ID)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	tpl, err := c.store.GetTemplate(project.ID, grant.Template)
	if err != nil || tpl.InventoryID == nil || *tpl.InventoryID != grant.Inventory || c.checkCloudTask(tpl, task) != nil {
		w.WriteHeader(http.StatusConflict)
		return
	}
	if !batch.Syntax(r.Context(), req.Body) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}
	created, err := taskPool(r).AddScript(r.Context(), task, *user, req)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	helpers.WriteJSON(w, http.StatusCreated, map[string]int{"id": created.ID})
}

func (c *TaskController) ScriptResult(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	project := helpers.GetFromContext(r, "project").(db.Project)
	user := helpers.UserFromContext(r)
	id, ok := helpers.GetIntParamOrAbort("run_id", w, r)
	if !ok {
		return
	}
	grant, enabled := batch.Scope(c.store, project.ID, user.ID)
	task, err := c.store.GetTask(project.ID, id)
	if !enabled || err != nil || task.UserID == nil || *task.UserID != user.ID || task.TemplateID != grant.Template || task.Params[batch.Marker] == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	query := r.URL.Query()
	seen, valid := scriptSlots(query.Get("seen"))
	if !valid {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	req, outputs, err := batch.Read(c.store, task, seen...)
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	response := map[string]any{"id": id, "status": task.Status, "done": task.Status.IsFinished(), "outputs": outputs, "digest": req.Digest()}
	if !query.Has("seen") {
		response["request"] = req
	}
	helpers.WriteJSON(w, http.StatusOK, response)
}

func scriptSlots(value string) ([]int, bool) {
	if value == "" {
		return nil, true
	}
	if len(value) > 2000 {
		return nil, false
	}
	var seen []int
	var used [501]bool
	for _, s := range strings.Split(value, ",") {
		i, err := strconv.Atoi(s)
		if err != nil || i < 1 || i > 500 || used[i] {
			return nil, false
		}
		used[i] = true
		seen = append(seen, i)
	}
	return seen, true
}
