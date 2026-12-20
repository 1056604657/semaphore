package assets

import (
	"context"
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
	hosts := []bcc.Host{host}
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
		body, err := d.GetAssetPackages(p.ID, inv.ID, k, 23)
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
