package projects

import (
	"net/http"

	"github.com/semaphoreui/semaphore/api/helpers"
	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/pkg/common_errors"
	"github.com/semaphoreui/semaphore/services/bcc"
)

func validateInventory(store db.Store, inv *db.Inventory) error {
	if err := db.ValidateInventory(store, inv); err != nil {
		return err
	}
	if inv.Type != db.InventoryBCC {
		return nil
	}
	cfg, err := bcc.Parse(inv.Inventory)
	if err != nil {
		return common_errors.NewValidationError(err.Error())
	}
	for _, a := range cfg.Accounts {
		if _, err = bcc.Credential(store, inv.ProjectID, a.KeyID); err != nil {
			return common_errors.NewValidationError(err.Error())
		}
	}
	return nil
}

// BCC inventories are fixed on the template. Use the same permissions as task creation.
func (c *TaskController) CloudTargets(decrypt bcc.Decryptor) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		project := helpers.GetFromContext(r, "project").(db.Project)
		task := helpers.GetFromContext(r, "task").(db.Task)
		tpl, err := c.resolveTaskTemplate(project.ID, &task)
		if err != nil {
			helpers.WriteError(w, err)
			return
		}
		if tpl.InventoryID == nil || tpl.App != db.AppAnsible {
			helpers.WriteError(w, db.ErrNotFound)
			return
		}
		inv, err := c.store.GetInventory(project.ID, *tpl.InventoryID)
		if err != nil {
			helpers.WriteError(w, err)
			return
		}
		if inv.Type != db.InventoryBCC {
			helpers.WriteJSON(w, http.StatusOK, map[string]bool{"enabled": false})
			return
		}
		if err = bcc.CheckTemplate(tpl); err != nil {
			helpers.WriteErrorStatus(w, err.Error(), http.StatusBadRequest)
			return
		}
		cfg, err := bcc.Parse(inv.Inventory)
		if err != nil {
			helpers.WriteErrorStatus(w, err.Error(), http.StatusBadRequest)
			return
		}
		if r.URL.Query().Get("describe") == "1" {
			providers := []string{"bcc"}
			if cfg.Demo {
				providers = append(providers, "volcengine")
			}
			helpers.WriteJSON(w, http.StatusOK, map[string]any{"enabled": true, "demo": cfg.Demo, "providers": providers})
			return
		}
		hosts, err := bcc.Discover(r.Context(), inv, c.store, decrypt)
		if err != nil {
			helpers.WriteErrorStatus(w, err.Error(), http.StatusBadRequest)
			return
		}
		if r.URL.Query().Get("preview_clouds") == "1" {
			hosts = hosts.WithPreviewClouds()
		}
		helpers.WriteJSON(w, http.StatusOK, hosts)
	}
}

func (c *TaskController) checkCloudTask(tpl db.Template, task db.Task) error {
	if tpl.App != db.AppAnsible || tpl.InventoryID == nil {
		return nil
	}
	inv, err := c.store.GetInventory(tpl.ProjectID, *tpl.InventoryID)
	if err != nil {
		return err
	}
	if inv.Type == db.InventoryBCC {
		if _, err = bcc.Selection(task, tpl, inv); err != nil {
			return common_errors.NewValidationError(err.Error())
		}
	} else if task.Params["bcc_targets"] != nil {
		return common_errors.NewValidationError("BCC inventory changed, reload the template")
	}
	return nil
}
