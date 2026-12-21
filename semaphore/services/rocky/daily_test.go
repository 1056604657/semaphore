package rocky

import (
	"testing"
	"time"

	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/db/sql"
	"github.com/semaphoreui/semaphore/services/assets"
	"github.com/semaphoreui/semaphore/services/bcc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type dailyStore struct {
	db.Store
	admin bool
}

func (s *dailyStore) GetUser(id int) (db.User, error) {
	if !s.admin {
		return db.User{}, db.ErrNotFound
	}
	return db.User{ID: id, Admin: true}, nil
}

func TestDailyClaimsAndPublication(t *testing.T) {
	old := "2.20.24.ops6"
	store := &dailyStore{sql.InitConfigCreateTestStoreAt(&old), true}
	require.NoError(t, db.Migrate(store, nil))
	project, err := store.CreateProject(db.Project{Name: "Test daily"})
	require.NoError(t, err)
	get := func() db.RockyDaily { row, e := store.GetRockyDaily(project.ID); require.NoError(t, e); return row }
	getPlan := func() Daily { d, e := ParseDaily(get()); require.NoError(t, e); return d }
	plan := getPlan()
	for _, timer := range plan.Timers {
		assert.False(t, timer.Enabled)
	}
	start := time.Date(2026, 1, 1, 16, 0, 0, 0, time.UTC)
	plan.Timers[InspectionStep].Enabled = true
	require.Error(t, Configure(store, get(), 1, plan.Settings, start))
	plan.Timers[InspectionStep].Enabled = false
	plan.Timers[ReportStep].Enabled = true
	plan.Timers[FeedStep].Enabled = true
	require.NoError(t, Configure(store, get(), 1, plan.Settings, start))
	rows, err := store.ListRockyDaily()
	require.NoError(t, err)
	require.Len(t, rows, 1)
	s := Scheduler{Store: store}
	ctx := t.Context()
	require.NoError(t, s.tick(ctx, rows[0], start))
	assert.Zero(t, getPlan().Steps[0].Started)
	require.NoError(t, s.tick(ctx, rows[0], start.Add(time.Hour)))
	require.ErrorIs(t, s.tick(ctx, rows[0], start.Add(time.Hour)), db.ErrInvalidOperation)
	assert.Equal(t, "queued", getPlan().Steps[0].Status)
	require.NoError(t, s.tick(ctx, get(), start.Add(4*time.Hour)))
	assert.Empty(t, getPlan().Steps[ReportStep].Status)
	feed, err := store.GetRockyFeed()
	require.NoError(t, err)
	feed.Running = false
	feed.Pages, feed.Next, feed.Total = 1, 1, 10
	feed.Updated = time.Now().UnixMilli()
	feed.Completed = feed.Updated
	require.NoError(t, store.SaveRockyFeed(feed, nil))
	for range 2 {
		require.NoError(t, s.tick(ctx, get(), start.Add(4*time.Hour)))
	}
	assert.Equal(t, "success", getPlan().Steps[0].Status)
	assert.Equal(t, "partial", getPlan().Steps[ReportStep].Status)
	saved, err := Saved(store, project.ID)
	require.NoError(t, err)
	require.NotNil(t, saved)
	assert.Equal(t, feed.Updated, saved.FeedTime)
	other, err := Saved(store, project.ID+1)
	require.NoError(t, err)
	assert.Nil(t, other)
	revision := get().Revision
	require.NoError(t, s.tick(ctx, get(), start.Add(5*time.Hour)))
	assert.Equal(t, revision, get().Revision)
	store.admin = false
	require.NoError(t, s.tick(ctx, get(), start.Add(25*time.Hour)))
	assert.Equal(t, "permission", getPlan().Steps[0].Status)
}

func TestScheduledTargets(t *testing.T) {
	now := time.Now()
	h := &assets.Asset{Host: bcc.Host{Target: bcc.Target{Hostname: "web", Account: "A", Region: "bj"}, Status: "Running"}, State: "current"}
	snapshot := assets.Snapshot{Rows: map[string]*assets.Asset{"one": h}, Synced: &now}
	task, partial := inspectionTask(1, 2, "binding", snapshot, now)
	require.NotNil(t, task)
	assert.False(t, partial)
	assert.Equal(t, []string{"web"}, task.Params["limit"])
	assert.Empty(t, task.Environment)
	snapshot.Failed = []string{"A / bj"}
	task, partial = inspectionTask(1, 2, "binding", snapshot, now)
	assert.True(t, partial)
	assert.Nil(t, task)
	snapshot.Failed = nil
	task, _ = inspectionTask(1, 2, "binding", snapshot, now.Add(25*time.Hour))
	assert.Nil(t, task)
}

func TestChangesRequireNewPositiveEvidence(t *testing.T) {
	now := time.Now()
	h := Host{ID: "1", Account: "A", Region: "bj", At: &now}
	prev := ImpactReport{Report: Report{At: now.Add(-time.Hour), Rows: []Host{h}}, Groups: []ImpactGroup{{Major: 9, CVEs: []string{"old"}, Patches: []Patch{{Evidence: Evidence{Name: "lib", Arch: "x86_64", Fixed: "0:2-1"}, Hosts: []int{0}}}}}}
	pkg := assets.Package{Name: "lib", Arch: "x86_64", Version: "0:2-1", Vendor: "Rocky Linux"}
	index := map[int]map[string][]installed{9: {"lib/x86_64": {{host: 0, pkg: pkg}}}}
	for _, tc := range []struct {
		name  string
		rows  []Host
		fixed bool
	}{
		{"fixed", []Host{h}, true}, {"missing", nil, false}, {"old", []Host{{ID: "1", Account: "A", Region: "bj", At: &prev.At}}, false}, {"unreachable", []Host{{ID: "1", Account: "A", Region: "bj", At: &now, Reason: "unreachable"}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := ImpactReport{Report: Report{Rows: tc.rows}, Groups: []ImpactGroup{{CVEs: []string{"new"}}}}
			r.changes(&prev, index)
			assert.Equal(t, []string{"new"}, r.Added)
			if tc.fixed {
				assert.Equal(t, []string{"old"}, r.Resolved)
			} else {
				assert.Empty(t, r.Resolved)
				assert.Equal(t, []string{"old"}, r.Unknown)
			}
		})
	}
}

type inspectionStore struct {
	*dailyStore
	inv db.Inventory
	tpl db.Template
}

func (s *inspectionStore) GetInventory(int, int) (db.Inventory, error) { return s.inv, nil }
func (s *inspectionStore) GetTemplate(int, int) (db.Template, error)   { return s.tpl, nil }
func (s *inspectionStore) GetAccessKey(int, int) (db.AccessKey, error) {
	return db.AccessKey{Type: db.AccessKeySSH}, nil
}

func TestInspectionBindingRevocation(t *testing.T) {
	store := &inspectionStore{dailyStore: &dailyStore{sql.InitConfigCreateTestStore(), true}}
	project, err := store.CreateProject(db.Project{Name: "Scheduled"})
	require.NoError(t, err)
	user, inventory, key := 42, 1, 2
	store.inv = db.Inventory{ID: inventory, ProjectID: project.ID, Type: db.InventoryBCC, SSHKeyID: &key, Inventory: `{"accounts":[{"name":"A","region":"bj","key_id":5}]}`}
	store.tpl = db.Template{ID: 4, ProjectID: project.ID, InventoryID: &inventory, App: db.AppAnsible, Playbook: "playbooks/inspection.yml", TaskParams: db.MapStringAnyField{"allow_override_limit": true}}
	row, err := store.GetRockyDaily(project.ID)
	require.NoError(t, err)
	plan, err := ParseDaily(row)
	require.NoError(t, err)
	plan.Timers[InspectionStep].Enabled = true
	plan.Templates = []int{4, 4}
	require.Error(t, Configure(store, row, user, plan.Settings, time.Now()))
	plan.Templates = []int{4}
	require.NoError(t, Configure(store, row, user, plan.Settings, time.Now()))
	row, err = store.GetRockyDaily(project.ID)
	require.NoError(t, err)
	plan, err = ParseDaily(row)
	require.NoError(t, err)
	task := db.Task{TemplateID: 4, UserID: &user, ProjectID: project.ID, Params: db.MapStringAnyField{InspectionMarker: plan.Bindings[4]}}
	assert.True(t, AuthorizedInspection(store, task, &store.inv))
	store.admin = false
	assert.False(t, AuthorizedInspection(store, task, &store.inv))
	store.admin = true
	store.tpl.Playbook = "playbooks/other.yml"
	assert.False(t, AuthorizedInspection(store, task, &store.inv))
	store.tpl.Playbook = "playbooks/inspection.yml"
	store.inv.Inventory = `{"accounts":[{"name":"B","region":"bj","key_id":8}]}`
	assert.False(t, AuthorizedInspection(store, task, &store.inv))
}
