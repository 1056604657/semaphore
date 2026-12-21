package rocky

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/db/sql"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFeedLifecycle(t *testing.T) {
	old := "2.20.22.ops4"
	store := sql.InitConfigCreateTestStoreAt(&old)
	require.NoError(t, db.Migrate(store, nil))
	raw := []byte(`{"page":0,"total":102,"advisories":[
 {"type":"TYPE_SECURITY","name":"RLSA-2025:1001","severity":"SEVERITY_CRITICAL","publishedAt":"2025-01-01T00:00:00Z",
 "synopsis":"Example update","affectedProducts":["Rocky Linux 9"],"cves":[{"name":"CVE-2025-1234"}],
 "rpms":{"Rocky Linux 9":{"nvras":["example-lib-1:1.2-3.el9.x86_64.rpm","example-lib-1:1.2-3.el9.src.rpm"]}}},
 {"type":"TYPE_BUGFIX","name":"RLBA-2025:1001"}]}`)
	raw = []byte(strings.Replace(string(raw), `{"type":"TYPE_BUGFIX"`, strings.Repeat(`{"type":"TYPE_BUGFIX"},`, 98)+`{"type":"TYPE_BUGFIX"`, 1))
	read := func(_ context.Context, p int) ([]db.RockyAdvisory, int, error) {
		if p == 1 {
			return nil, 102, nil
		}
		return parsePage(raw, p)
	}
	now := time.Now()
	ctx := context.Background()
	require.NoError(t, refresh(ctx, store, false, now, nil))
	require.NoError(t, RequestSync(store))
	require.NoError(t, refresh(ctx, store, false, now, read))
	require.NoError(t, RequestSync(store))
	state, err := store.GetRockyFeed()
	require.NoError(t, err)
	assert.Equal(t, 1, state.Next)
	assert.Equal(t, 2, state.Pages)
	page, err := store.ListRockyAdvisories(db.RockyFilter{Search: "example-lib", Major: 9})
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	assert.Empty(t, page.Items[0].Fixes)
	assert.Equal(t, 1, page.Counts["critical"])
	detail, err := store.GetRockyAdvisory("RLSA-2025:1001", 9)
	require.NoError(t, err)
	require.Len(t, detail.Fixes, 1)
	assert.Equal(t, "1:1.2-3.el9", detail.Fixes[0].Version)
	assert.NotEmpty(t, detail.Digest)
	assert.Equal(t, []string{"CVE-2025-1234"}, detail.CVEs)
	fail := func(_ context.Context, p int) ([]db.RockyAdvisory, int, error) {
		assert.Equal(t, 1, p)
		return nil, 0, errors.New("offline")
	}
	require.Error(t, refresh(ctx, store, false, now.Add(3*time.Minute), fail))
	page, err = store.ListRockyAdvisories(db.RockyFilter{Search: "cve-2025-1234"})
	require.NoError(t, err)
	assert.True(t, page.Feed.Failed)
	assert.True(t, page.Feed.Running)
	assert.Equal(t, 1, page.Feed.Next)
	require.NoError(t, refresh(ctx, store, false, now.Add(3*time.Minute), nil))
	require.Error(t, refresh(ctx, store, false, now.Add(5*time.Minute), fail))
	require.Error(t, refresh(ctx, store, false, now.Add(7*time.Minute), fail))
	state2, err := store.GetRockyFeed()
	require.NoError(t, err)
	assert.False(t, state2.Running)
	assert.Equal(t, 1, state2.Next)
	require.NoError(t, RequestSync(store))
	assert.Equal(t, state.Updated, page.Feed.Updated)
	assert.Len(t, page.Items, 1)
	assert.ErrorIs(t, store.SaveRockyFeed(state, nil), db.ErrInvalidOperation)
	_, _, err = parsePage(raw, 1)
	assert.Error(t, err)
	require.NoError(t, refresh(ctx, store, false, now.Add(time.Hour), read))
	page, err = store.ListRockyAdvisories(db.RockyFilter{})
	require.NoError(t, err)
	assert.Len(t, page.Items, 1)
	assert.False(t, page.Feed.Failed)
	assert.False(t, page.Feed.Running)
	assert.Equal(t, 2, page.Feed.Next)
	assert.NotZero(t, page.Feed.Completed)
}

func TestSyncLeaseAndRecovery(t *testing.T) {
	d := sql.InitConfigCreateTestStore()
	ctx := t.Context()
	now := time.Now()
	require.NoError(t, RequestSync(d))
	err := refresh(ctx, d, false, now, func(ctx context.Context, n int) ([]db.RockyAdvisory, int, error) {
		require.NoError(t, refresh(ctx, d, false, now, nil))
		return nil, 0, statusError(503)
	})
	require.Error(t, err)
	f, err := d.GetRockyFeed()
	require.NoError(t, err)
	assert.Equal(t, 503, f.HTTPStatus)
	assert.Equal(t, "http", f.Error)
	assert.Equal(t, 0, f.Next)
	require.NoError(t, refresh(ctx, d, false, now.Add(time.Minute), func(ctx context.Context, n int) ([]db.RockyAdvisory, int, error) { return nil, 1, nil }))
	f, err = d.GetRockyFeed()
	require.NoError(t, err)
	assert.False(t, f.Failed)
	assert.False(t, f.Running)
	assert.Empty(t, f.Error)
	_, _, err = parsePage([]byte(`{"total":152,"page":0,"advisories":[{}]}`), 0)
	require.Error(t, err)
}

// Legacy single-page manual sync saved Next but did not store the raw total.
// A manual run after upgrade must establish a fresh baseline from page zero.
func TestLegacyCursorAndScheduledUpdates(t *testing.T) {
	store := sql.InitConfigCreateTestStore()
	ctx := t.Context()
	now := time.Now()
	feed, err := store.GetRockyFeed()
	require.NoError(t, err)
	feed.Next, feed.Pages, feed.Updated = 1, 142, now.UnixMilli()
	require.NoError(t, store.SaveRockyFeed(feed, nil))
	require.NoError(t, RequestSync(store))
	var pages []int
	read := func(_ context.Context, page int) ([]db.RockyAdvisory, int, error) {
		pages = append(pages, page)
		return nil, 101, nil
	}
	require.NoError(t, refresh(ctx, store, false, now, read))
	require.NoError(t, refresh(ctx, store, false, now.Add(time.Minute), read))
	require.NoError(t, refresh(ctx, store, true, now.Add(time.Hour), read))
	require.NoError(t, refresh(ctx, store, false, now.Add(7*time.Hour), read))
	assert.Equal(t, []int{0, 1}, pages)
	require.NoError(t, refresh(ctx, store, true, now.Add(7*time.Hour), read))
	feed, err = store.GetRockyFeed()
	require.NoError(t, err)
	assert.False(t, feed.Running)
	assert.Equal(t, 2, feed.Next)
	assert.Equal(t, now.Add(time.Minute).UnixMilli(), feed.Completed)
	require.NoError(t, refresh(ctx, store, true, now.Add(8*24*time.Hour), read))
	feed, err = store.GetRockyFeed()
	require.NoError(t, err)
	assert.True(t, feed.Running)
	assert.Equal(t, 1, feed.Next)
	assert.Equal(t, []int{0, 1, 0, 0}, pages)
}
