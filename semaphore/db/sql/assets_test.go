package sql

import (
	"github.com/semaphoreui/semaphore/db"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestAssetSnapshotIsolation(t *testing.T) {
	d := InitConfigCreateTestStore()
	project, err := d.CreateProject(db.Project{Name: "asset test"})
	require.NoError(t, err)
	inv, err := d.CreateInventory(db.Inventory{ProjectID: project.ID, Name: "preview", Type: db.InventoryBCC, Inventory: `{"demo":true}`})
	require.NoError(t, err)
	initial := db.AssetSnapshot{Payload: "first"}
	require.NoError(t, d.SaveAssetSnapshot(inv, initial, map[string]string{"k": "sample"}, 7))
	require.ErrorIs(t, d.SaveAssetSnapshot(inv, initial, nil, 0), db.AssetConflict{})
	snap, err := d.GetAssetSnapshot(project.ID, inv.ID)
	require.NoError(t, err)
	require.Equal(t, "first", snap.Payload)
	require.NoError(t, d.SaveAssetSnapshot(inv, snap, nil, 0))
	require.ErrorIs(t, d.SaveAssetSnapshot(inv, snap, nil, 0), db.AssetConflict{})
	wrong, err := d.GetAssetSnapshot(project.ID+1, inv.ID)
	require.NoError(t, err)
	require.Zero(t, wrong)
	packages, err := d.GetAssetPackages(inv.ProjectID, inv.ID, "k", 7)
	require.NoError(t, err)
	require.Equal(t, "sample", packages)
	_, err = d.GetAssetPackages(inv.ProjectID+1, inv.ID, "k", 7)
	require.ErrorIs(t, err, db.ErrNotFound)
	require.NoError(t, d.DeleteInventory(inv.ProjectID, inv.ID))
}
