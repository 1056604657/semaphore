package assets

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/db/sql"
	"github.com/semaphoreui/semaphore/services/bcc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAssetReconcile(t *testing.T) {
	cfg := bcc.Config{Accounts: []bcc.Account{{Name: "A", Region: "bj", KeyID: 1}, {Name: "B", Region: "gz", KeyID: 2}}}
	first := bcc.Host{Target: bcc.Target{ID: "1", Account: "A", Region: "bj", Hostname: "web"}}
	second := bcc.Host{Target: bcc.Target{ID: "2", Account: "B", Region: "gz", Hostname: "db"}}
	s := Snapshot{Rows: map[string]*Asset{}}
	t0 := time.Now().UTC()
	r := bcc.Result{Hosts: []bcc.Host{first, second}, Total: 2}
	require.NoError(t, reconcile(&s, cfg, r, t0, 5))
	a, b := s.Rows[key(cfg, first.Target)], s.Rows[key(cfg, second.Target)]
	require.NoError(t, reconcile(&s, cfg, bcc.Result{Failed: []string{"A / bj"}, Total: 2}, t0.Add(time.Minute), 5))
	assert.Equal(t, "unknown", a.State)
	assert.Equal(t, "missing", b.State)
	assert.Equal(t, t0, b.Seen)
	assert.ErrorIs(t, reconcile(&s, cfg, r, t0, 5), db.AssetConflict{})
	r.Hosts[0].IP = "192.0.2.10"
	require.NoError(t, reconcile(&s, cfg, r, t0.Add(2*time.Minute), 5))
	assert.Equal(t, "current", a.State)
	assert.Equal(t, []string{"ip", "restored"}, a.History[0].Fields)
	assert.Equal(t, "current", b.State)
	for i := 1; i <= 25; i++ {
		a.record(Event{Task: i})
	}
	assert.Len(t, a.History, 20)
	assert.Equal(t, 25, a.History[0].Task)
}

func TestAssetRecord(t *testing.T) {
	d := sql.InitConfigCreateTestStore()
	p, err := d.CreateProject(db.Project{Name: "Test assets"})
	require.NoError(t, err)
	inv, err := d.CreateInventory(db.Inventory{ProjectID: p.ID, Name: "Live", Type: db.InventoryBCC, Inventory: `{"accounts":[{"name":"A","region":"bj","key_id":1}]}`})
	require.NoError(t, err)
	user := 6
	task := db.Task{ID: 23, ProjectID: p.ID, UserID: &user}
	host := bcc.Host{Target: bcc.Target{ID: "1", Account: "A", Region: "bj", Hostname: "web"}}
	hosts := bcc.Result{Hosts: []bcc.Host{host}, VerifiedAccounts: []bcc.Account{{Name: "A", Region: "bj", KeyID: 1}}}
	data := map[string]Observation{
		"web":   {SSH: "reachable", Facts: &Facts{OS: "Rocky"}, Packages: []Package{{Name: "rpm", Version: "0:1-1", Arch: "x86_64"}}},
		"other": {SSH: "reachable"},
	}
	at := time.Now().UTC()
	require.NoError(t, Record(d, inv, task, hosts, at, data))
	task.ID++
	require.NoError(t, Record(d, inv, task, hosts, at.Add(time.Minute), map[string]Observation{"web": {SSH: "unreachable"}}))
	require.NoError(t, Record(d, inv, task, hosts, at.Add(-time.Minute), data))
	s, err := Read(d, inv)
	require.NoError(t, err)
	require.Len(t, s.Rows, 1)
	for k, a := range s.Rows {
		assert.Equal(t, "unreachable", a.SSH)
		require.NotNil(t, a.Facts)
		assert.Equal(t, "Rocky", a.Facts.OS)
		assert.Equal(t, 23, a.PackageTask)
		assert.Equal(t, 1, a.PackageCount)
		assert.Equal(t, 24, a.History[0].Task)
		body, err := d.GetCloudPackages(p.ID, k, 23)
		require.NoError(t, err)
		assert.JSONEq(t, `[{"name":"rpm","version":"0:1-1","arch":"x86_64"}]`, body)
	}
	inv.Inventory = `{"accounts":[{"name":"A","region":"bj","key_id":2}]}`
	s, err = Read(d, inv)
	require.NoError(t, err)
	assert.Empty(t, s.Rows)
	assert.ErrorIs(t, Record(d, inv, task, hosts, at, data), db.ErrInvalidOperation)
	inv.Inventory = `{"demo":true}`
	assert.ErrorIs(t, Record(d, inv, task, hosts, at, data), db.ErrInvalidOperation)
}

func TestAssetDemo(t *testing.T) {
	d := sql.InitConfigCreateTestStore()
	p, err := d.CreateProject(db.Project{Name: "Demo assets"})
	require.NoError(t, err)
	inv, err := d.CreateInventory(db.Inventory{ProjectID: p.ID, Name: "Demo", Type: db.InventoryBCC, Inventory: `{"demo":true}`})
	require.NoError(t, err)
	s, err := Sync(context.Background(), d, inv, nil, 5)
	require.NoError(t, err)
	assert.Equal(t, 24, s.Sources)
	assert.Len(t, s.Rows, 420)
	loaded, err := Read(d, inv)
	require.NoError(t, err)
	assert.Equal(t, s, loaded)
}

func TestLegacyOverlapAndMigration(t *testing.T) {
	store := sql.InitConfigCreateTestStore()
	p, err := store.CreateProject(db.Project{Name: "Shared fleet"})
	require.NoError(t, err)
	now := time.Now().UTC().Truncate(time.Second)
	var inventories []db.Inventory
	for i, name := range []string{"North", "all"} {
		acc := bcc.Account{Name: name, KeyID: 42, Region: "bj"}
		cfg := bcc.Config{Accounts: []bcc.Account{acc}, Concurrency: 10}
		body, e := json.Marshal(cfg)
		require.NoError(t, e)
		inv, e := store.CreateInventory(db.Inventory{ProjectID: p.ID, Name: name, Type: db.InventoryBCC, Inventory: string(body)})
		require.NoError(t, e)
		inventories = append(inventories, inv)
		at := now.Add(time.Duration(i-1) * time.Hour)
		h := &Asset{Host: bcc.Host{Target: bcc.Target{ID: "i-1", Hostname: name, Account: name, Region: "bj"}, Status: "Running"}, Seen: at, State: "current"}
		k := legacyKey(cfg, h.Target)
		packages := map[string]string{}
		if i == 0 {
			h.Checked, h.Inspected, h.PackageTime = &at, &at, &at
			h.SSH, h.PackageTask, h.PackageCount = "reachable", 21, 1
			packages[k] = `[{"name":"example"}]`
		}
		snapshot := Snapshot{Rows: map[string]*Asset{k: h}, Synced: &at, Bindings: digest([]any{false, cfg.Accounts})}
		body, e = json.Marshal(snapshot)
		require.NoError(t, e)
		require.NoError(t, store.SaveAssetSnapshot(inv, db.AssetSnapshot{Payload: string(body)}, packages, 21))
	}
	check := func() {
		s, e := Read(store, inventories[1])
		require.NoError(t, e)
		require.Len(t, s.Rows, 1)
		for k, h := range s.Rows {
			assert.Equal(t, "all", h.Hostname)
			assert.Equal(t, "current", h.State)
			assert.Equal(t, "reachable", h.SSH)
			assert.Equal(t, 21, h.PackageTask)
			pkg, e := Packages(store, inventories[1], k, h)
			require.NoError(t, e)
			assert.JSONEq(t, `[{"name":"example"}]`, pkg)
			_, e = store.GetCloudPackages(p.ID+1, k, 21)
			assert.Error(t, e)
		}
	}
	check()
	require.NoError(t, Preserve(store, inventories[0]))
	require.NoError(t, store.DeleteInventory(p.ID, inventories[0].ID))
	check()
}

func TestIndependentSourceFreshness(t *testing.T) {
	now := time.Now().UTC()
	old := now.Add(-25 * time.Hour)
	f := Fleet{"1/bj": {Synced: &old}, "2/bj": {Synced: &now}, "3/bj": {Synced: &now, Failed: []string{"legacy"}}}
	s := f.View(bcc.Config{Accounts: []bcc.Account{{Name: "A", KeyID: 1, Region: "bj"}, {Name: "B", KeyID: 2, Region: "bj"}, {Name: "C", KeyID: 3, Region: "bj"}}})
	assert.False(t, s.Current("A / bj", now))
	assert.True(t, s.Current("B / bj", now))
	assert.False(t, s.Current("C / bj", now))
}

func TestPackageSummaryOnlyCountsFreshSnapshots(t *testing.T) {
	now := time.Now()
	old := now.Add(-25 * time.Hour)
	h := &Asset{Host: bcc.Host{Target: bcc.Target{Account: "A", Region: "bj"}, Status: "Running"}, State: "current", SSH: "reachable", Inspected: &now, PackageTime: &now, PackageCount: 1, PackageTask: 3}
	snap := Snapshot{Sources: 2, SyncTimes: map[string]*time.Time{"A / bj": &now, "B / bj": &old}, Rows: map[string]*Asset{"test": h}}
	assert.Equal(t, PackageSummary{Hosts: 1, Sources: 2, Missing: 1, Fresh: 1, Latest: &now}, snap.PackageSummary(now))
	h.PackageTime = &old
	assert.Zero(t, snap.PackageSummary(now).Fresh)
	h.PackageTime = &now
	snap.Failed = []string{"A / bj"}
	assert.Zero(t, snap.PackageSummary(now).Fresh)
	assert.Equal(t, 2, snap.PackageSummary(now).Missing)
}
