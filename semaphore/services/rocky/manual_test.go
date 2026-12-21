package rocky

import (
	"testing"
	"time"

	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/db/sql"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestManualRunDoesNotConsumeSchedule(t *testing.T) {
	store := &dailyStore{sql.InitConfigCreateTestStore(), true}
	project, err := store.CreateProject(db.Project{Name: "On demand"})
	require.NoError(t, err)
	get := func() db.RockyDaily { row, e := store.GetRockyDaily(project.ID); require.NoError(t, e); return row }
	read := func() Daily { d, e := ParseDaily(get()); require.NoError(t, e); return d }
	start := time.Date(2026, 1, 1, 16, 0, 0, 0, time.UTC)
	s := Scheduler{Store: store}
	d := read()
	d.Timers[ReportStep].Enabled = true
	require.NoError(t, Configure(store, get(), 10, d.Settings, start))
	row := get()
	require.Error(t, RequestRun(store, row, 11, "other", nil, false, start))
	require.Error(t, RequestRun(store, row, 11, "inspection", nil, true, start))
	require.NoError(t, RequestRun(store, row, 11, "feed", nil, false, start))
	require.Error(t, RequestRun(store, row, 11, "feed", nil, false, start))
	require.Error(t, RequestRun(store, get(), 11, "report", nil, false, start))
	require.Error(t, Configure(store, get(), 11, d.Settings, start))
	feed, err := store.GetRockyFeed()
	require.NoError(t, err)
	feed.Updated = start.UnixMilli()
	feed.Completed = feed.Updated
	feed.Pages, feed.Next, feed.Total = 1, 1, 1
	require.NoError(t, store.SaveRockyFeed(feed, nil))
	tick := func(at time.Time) { require.NoError(t, s.tick(t.Context(), get(), at)) }
	tick(start)
	assert.Equal(t, "queued", read().Manual.Steps[FeedStep].Status)
	feed, err = store.GetRockyFeed()
	require.NoError(t, err)
	assert.True(t, feed.Running, "manual sync refreshes even if recently synchronized")
	feed.Running = false
	feed.Next = 1
	require.NoError(t, store.SaveRockyFeed(feed, nil))
	tick(start)
	assert.Equal(t, "success", read().Manual.Steps[FeedStep].Status)
	require.NoError(t, RequestRun(store, get(), 11, "report", nil, false, start))
	tick(start)
	current := read()
	assert.Equal(t, "partial", current.Manual.Steps[ReportStep].Status)
	assert.Equal(t, "success", current.Manual.Steps[FeedStep].Status)
	assert.Equal(t, 11, current.Manual.User)
	assert.Equal(t, 10, current.Owner)
	assert.Equal(t, d.Settings, current.Settings)
	assert.Equal(t, start.UnixMilli(), current.Saved)
	assert.Empty(t, current.Steps[ReportStep].Day)
	tick(start.Add(4 * time.Hour))
	assert.Equal(t, "2026-01-02", read().Steps[ReportStep].Day)
}

func TestManualInspectionGrant(t *testing.T) {
	store := &inspectionStore{dailyStore: &dailyStore{sql.InitConfigCreateTestStore(), true}}
	project, err := store.CreateProject(db.Project{Name: "Once"})
	require.NoError(t, err)
	user, inventory, key := 12, 1, 3
	store.inv = db.Inventory{ID: inventory, ProjectID: project.ID, Type: db.InventoryBCC, SSHKeyID: &key, Inventory: `{"accounts":[{"name":"A","region":"bj","key_id":5}]}`}
	store.tpl = db.Template{ID: 4, ProjectID: project.ID, InventoryID: &inventory, App: db.AppAnsible, RepositoryID: 8, Playbook: SystemCheckPlaybook, TaskParams: db.MapStringAnyField{"allow_override_limit": true}}
	get := func() db.RockyDaily { row, e := store.GetRockyDaily(project.ID); require.NoError(t, e); return row }
	now := time.Now()
	for _, action := range []string{"all", "inspection"} {
		require.Error(t, RequestRun(store, get(), user, action, []int{4}, false, now))
		require.Error(t, RequestRun(store, get(), user, action, []int{4, 4}, true, now))
	}
	require.NoError(t, RequestRun(store, get(), user, "inspection", []int{4}, true, now))
	d, err := ParseDaily(get())
	require.NoError(t, err)
	assert.False(t, d.Timers[InspectionStep].Enabled)
	m := d.Manual
	task := db.Task{ProjectID: project.ID, TemplateID: 4, UserID: &user, Params: db.MapStringAnyField{InspectionMarker: m.ID + m.Bindings[4]}}
	assert.False(t, AuthorizedInspection(store, task, nil))
	m.Steps[InspectionStep].Status = "running"
	require.NoError(t, d.save(store, get(), nil))
	assert.True(t, AuthorizedInspection(store, task, &store.inv))
	other := user + 1
	task.UserID = &other
	assert.False(t, AuthorizedInspection(store, task, nil))
	task.UserID = &user
	m.Steps[InspectionStep].Status = "queued"
	m.Steps[InspectionStep].Tasks = []int{21}
	require.NoError(t, d.save(store, get(), nil))
	assert.False(t, AuthorizedInspection(store, task, nil))
	task.ID = 21
	assert.True(t, AuthorizedInspection(store, task, nil))
	store.admin = false
	assert.False(t, AuthorizedInspection(store, task, nil))
	store.admin = true
	m.Steps[InspectionStep].Status = "success"
	require.NoError(t, d.finish(store, get(), &m.Steps[InspectionStep], nil))
	assert.False(t, AuthorizedInspection(store, task, nil))
	require.NoError(t, RequestRun(store, get(), user, "all", []int{4}, true, now))
	store.admin = false
	scheduler := Scheduler{Store: store}
	require.NoError(t, scheduler.tick(t.Context(), get(), now))
	d, err = ParseDaily(get())
	require.NoError(t, err)
	assert.Equal(t, "permission", d.Manual.Steps[FeedStep].Status)
	for _, step := range d.Manual.Steps[1:] {
		assert.Equal(t, "skipped", step.Status)
	}
	assert.False(t, d.Busy())
	assert.Empty(t, d.Manual.Bindings)
}
