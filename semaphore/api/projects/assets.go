package projects

import (
	"encoding/json"
	"net/http"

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
	key := mux.Vars(r)["asset_key"]
	a := snapshot.Rows[key]
	if a == nil || a.PackageTask == 0 {
		helpers.WriteError(w, db.ErrNotFound)
		return
	}
	payload, err := store.GetAssetPackages(inv.ProjectID, inv.ID, key, a.PackageTask)
	if err != nil {
		helpers.WriteError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, json.RawMessage(payload))
}
