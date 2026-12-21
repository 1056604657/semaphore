package bcc

import (
	"encoding/json"
	"testing"

	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/db/sql"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDirectoryAndScopes(t *testing.T) {
	store := sql.InitConfigCreateTestStore()
	p, err := store.CreateProject(db.Project{Name: "Operations"})
	require.NoError(t, err)
	var managed []Account
	for _, name := range []string{"A", "B", "C"} {
		key, e := store.CreateAccessKey(db.AccessKey{Name: name, ProjectID: &p.ID, Type: db.AccessKeyLoginPassword, Owner: db.AccessKeyShared})
		require.NoError(t, e)
		managed = append(managed, Account{Name: name, Region: "bj", KeyID: key.ID})
	}
	create := func(name string, cfg Config) db.Inventory {
		cfg.Concurrency = 10
		raw, e := json.Marshal(cfg)
		require.NoError(t, e)
		inv, e := store.CreateInventory(db.Inventory{ProjectID: p.ID, Name: name, Type: db.InventoryBCC, Inventory: string(raw)})
		require.NoError(t, e)
		return inv
	}
	all := create("all", Config{Accounts: managed[:2]})
	edit := all
	edit.Inventory = `{"all_accounts":true}`
	_, err = ResolveEdit(store, edit)
	require.Error(t, err)
	create("A", Config{Accounts: managed[:1]})
	create("preview", Config{Demo: true})
	d, err := Accounts(store, p.ID)
	require.NoError(t, err)
	assert.Len(t, d.Accounts, 2)
	require.NoError(t, d.Save(store, p.ID, managed[:2]))
	assert.ErrorIs(t, d.Save(store, p.ID, managed), db.AssetConflict{})
	dyn := create("Project", Config{All: true})
	sub := create("Selected", Config{SourceIDs: []string{managed[1].SourceID()}})
	d, err = Accounts(store, p.ID)
	require.NoError(t, err)
	require.Error(t, d.Save(store, p.ID, managed[:1]))
	require.NoError(t, d.Save(store, p.ID, managed))
	for _, tc := range []struct {
		inv  db.Inventory
		want []Account
	}{{dyn, managed}, {all, managed[:2]}, {sub, managed[1:2]}} {
		cfg, e := Resolve(store, tc.inv)
		require.NoError(t, e)
		assert.Equal(t, tc.want, cfg.Accounts)
	}
	other, err := store.CreateProject(db.Project{Name: "Other"})
	require.NoError(t, err)
	sub.ProjectID = other.ID
	_, err = Resolve(store, sub)
	require.Error(t, err)
	for _, raw := range []string{`{"all_accounts":true,"demo":true}`, `{"source_ids":[]}`, `{"all_accounts":true,"source_ids":["1/bj"]}`} {
		_, err = Parse(raw)
		assert.Error(t, err)
	}
}
