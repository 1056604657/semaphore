package projects

import (
	"encoding/json"
	"io"
	"net/http"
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
	req, outputs, err := batch.Read(c.store, task)
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, map[string]any{"id": id, "status": task.Status, "done": task.Status.IsFinished(), "request": req, "outputs": outputs, "digest": req.Digest()})
}
