package projects

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/gorilla/mux"
	"github.com/semaphoreui/semaphore/api/helpers"
	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/services/assets"
	"github.com/semaphoreui/semaphore/services/bcc"
)

func InventoryAssets(decrypt bcc.Decryptor) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		inv := helpers.GetFromContext(r, "inventory").(db.Inventory)
		store := helpers.Store(r)
		var snapshot assets.Snapshot
		var err error
		if r.Method == http.MethodPost {
			user := helpers.UserFromContext(r).ID
			snapshot, err = assets.Sync(r.Context(), store, inv, decrypt, user)
			if err == nil {
				helpers.EventLog(r, helpers.EventLogUpdate, helpers.EventLogItem{
					UserID: user, ProjectID: inv.ProjectID, ObjectType: db.EventInventory,
					ObjectID: inv.ID, Description: "Cloud asset inventory synchronized",
				})
			}
		} else {
			snapshot, err = assets.Read(store, inv)
		}
		if err != nil {
			helpers.WriteError(w, err)
			return
		}
		snapshot.Bindings = ""
		helpers.WriteJSON(w, http.StatusOK, snapshot)
	}
}

func AssetPackages(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	inv := helpers.GetFromContext(r, "inventory").(db.Inventory)
	store := helpers.Store(r)
	snapshot, err := assets.Read(store, inv)
	if err != nil {
		helpers.WriteError(w, err)
		return
	}
	writePackages(w, r, inv, snapshot)
}

func writePackages(w http.ResponseWriter, r *http.Request, inv db.Inventory, snapshot assets.Snapshot) {
	store := helpers.Store(r)
	key := mux.Vars(r)["asset_key"]
	a := snapshot.Rows[key]
	if a == nil || a.PackageTask == 0 {
		helpers.WriteError(w, db.ErrNotFound)
		return
	}
	payload, err := assets.Packages(store, inv, key, a)
	if err != nil {
		helpers.WriteError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, json.RawMessage(payload))
}

// CloudAccounts returns identifiers and labels only. AK/SK stay in Key Store.
func CloudAccounts(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	project := helpers.GetFromContext(r, "project").(db.Project)
	store := helpers.Store(r)
	d, err := bcc.Accounts(store, project.ID)
	if err != nil {
		helpers.WriteError(w, err)
		return
	}
	if r.Method == http.MethodPut {
		var change struct {
			Revision int           `json:"revision"`
			Managed  []bcc.Account `json:"managed"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536))
		dec.DisallowUnknownFields()
		if dec.Decode(&change) != nil || change.Managed == nil || dec.Decode(new(any)) != io.EOF {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if change.Revision != d.Revision {
			w.WriteHeader(http.StatusConflict)
			return
		}
		if err = d.Save(store, project.ID, change.Managed); err != nil {
			if errors.Is(err, db.AssetConflict{}) {
				w.WriteHeader(http.StatusConflict)
				return
			}
			helpers.WriteErrorStatus(w, "Check account names, credentials, regions and inventory references", http.StatusBadRequest)
			return
		}
		helpers.EventLog(r, helpers.EventLogUpdate, helpers.EventLogItem{
			UserID: helpers.UserFromContext(r).ID, ProjectID: project.ID, ObjectType: db.EventProject, ObjectID: project.ID, Description: "Updated BCC account directory",
		})
		w.WriteHeader(http.StatusNoContent)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, d)
}

func projectAssets(store db.Store, project int) (assets.Snapshot, error) {
	d, err := bcc.Accounts(store, project)
	if err != nil {
		return assets.Snapshot{}, err
	}
	fleet, _, err := assets.LoadFleet(store, project)
	s := fleet.View(d.ProjectConfig())
	s.Failed = append(s.Failed, d.Invalid...)
	return s, err
}

func ProjectAssets(decrypt bcc.Decryptor) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		project := helpers.GetFromContext(r, "project").(db.Project)
		store := helpers.Store(r)
		var snap assets.Snapshot
		var err error
		if r.Method == http.MethodPost {
			user := helpers.UserFromContext(r).ID
			snap, err = assets.SyncProject(r.Context(), store, project.ID, decrypt, user)
			if err == nil {
				helpers.EventLog(r, helpers.EventLogUpdate, helpers.EventLogItem{
					UserID: user, ProjectID: project.ID, ObjectType: db.EventProject, ObjectID: project.ID, Description: "Synchronized project cloud assets",
				})
			}
		} else {
			snap, err = projectAssets(store, project.ID)
		}
		if err != nil {
			helpers.WriteError(w, err)
			return
		}
		if r.URL.Query().Get("summary") == "1" {
			helpers.WriteJSON(w, http.StatusOK, snap.PackageSummary(time.Now()))
			return
		}
		helpers.WriteJSON(w, http.StatusOK, snap)
	}
}

func ProjectPackages(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	project := helpers.GetFromContext(r, "project").(db.Project)
	store := helpers.Store(r)
	s, err := projectAssets(store, project.ID)
	if err != nil {
		helpers.WriteError(w, err)
		return
	}
	writePackages(w, r, db.Inventory{ProjectID: project.ID}, s)
}
