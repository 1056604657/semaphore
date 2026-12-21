package sql

import (
	"fmt"
	"testing"

	"github.com/semaphoreui/semaphore/db"
	"github.com/stretchr/testify/require"
)

func TestBCCKeyRefs(t *testing.T) {
	store := InitConfigCreateTestStore()
	project, err := store.CreateProject(db.Project{Name: "cloud refs"})
	require.NoError(t, err)
	key, err := store.CreateAccessKey(db.AccessKey{ProjectID: &project.ID, Name: "query", Type: db.AccessKeyLoginPassword, LoginPassword: db.LoginPassword{Login: "lab", Password: "test"}})
	require.NoError(t, err)
	inv, err := store.CreateInventory(db.Inventory{ProjectID: project.ID, Name: "cloud", Type: db.InventoryBCC, Inventory: fmt.Sprintf(`{"accounts":[{"name":"lab","region":"bj","key_id":%d}]}`, key.ID)})
	require.NoError(t, err)
	refs, err := store.GetAccessKeyRefs(project.ID, key.ID)
	require.NoError(t, err)
	require.Equal(t, []db.ObjectReferrer{{ID: inv.ID, Name: inv.Name}}, refs.Inventories)
	key.OverrideSecret = true
	key.Type = db.AccessKeyString
	require.Error(t, store.UpdateAccessKey(key))
	key.Type = db.AccessKeyLoginPassword
	key.SourceStorageType = new(db.AccessKeySourceStorageEnv)
	require.Error(t, store.UpdateAccessKey(key))
	key.SourceStorageType = nil
	require.NoError(t, store.UpdateAccessKey(key))
	require.ErrorIs(t, store.DeleteAccessKey(project.ID, key.ID), db.ErrInvalidOperation)
	require.NoError(t, store.DeleteInventory(project.ID, inv.ID))
	require.NoError(t, store.DeleteAccessKey(project.ID, key.ID))
}

func TestManagedCredentialsCannotBeDeleted(t *testing.T) {
	store := InitConfigCreateTestStore()
	p, err := store.CreateProject(db.Project{Name: "Managed refs"})
	require.NoError(t, err)
	key, err := store.CreateAccessKey(db.AccessKey{ProjectID: &p.ID, Name: "cloud", Type: db.AccessKeyLoginPassword})
	require.NoError(t, err)
	state := db.AssetSnapshot{Payload: fmt.Sprintf(`[{"name":"lab","region":"bj","key_id":%d}]`, key.ID)}
	require.NoError(t, store.SaveCloudState(p.ID, "accounts", state, nil, nil))
	require.ErrorIs(t, store.DeleteAccessKey(p.ID, key.ID), db.ErrInvalidOperation)
	for i, cfg := range []string{`{"all_accounts":true}`, fmt.Sprintf(`{"source_ids":["%d/bj"]}`, key.ID)} {
		_, err = store.CreateInventory(db.Inventory{ProjectID: p.ID, Name: fmt.Sprint(i), Type: db.InventoryBCC, Inventory: cfg})
		require.NoError(t, err)
	}
	refs, err := store.GetAccessKeyRefs(p.ID, key.ID)
	require.NoError(t, err)
	require.Len(t, refs.Inventories, 2)
	require.Len(t, refs.CloudAccounts, 1)
}
