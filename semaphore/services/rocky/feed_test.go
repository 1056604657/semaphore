package rocky

import (
	"context"
	"errors"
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
	raw := []byte(`{"page":0,"total":115,"advisories":[
 {"type":"TYPE_SECURITY","name":"RLSA-2025:1001","severity":"SEVERITY_CRITICAL","publishedAt":"2025-01-01T00:00:00Z",
 "synopsis":"Example update","affectedProducts":["Rocky Linux 9"],"cves":[{"name":"CVE-2025-1234"}],
 "rpms":{"Rocky Linux 9":{"nvras":["example-lib-1:1.2-3.el9.x86_64.rpm","example-lib-1:1.2-3.el9.src.rpm"]}}},
 {"type":"TYPE_BUGFIX","name":"RLBA-2025:1001"}]}`)
	read := func(_ context.Context, p int) ([]db.RockyAdvisory, int, error) { return parsePage(raw, p) }
	now := time.Now()
	ctx := context.Background()
	require.NoError(t, refresh(ctx, store, false, now, read))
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
	assert.Equal(t, state.Updated, page.Feed.Updated)
	assert.Len(t, page.Items, 1)
	assert.ErrorIs(t, store.SaveRockyFeed(state, nil), db.ErrInvalidOperation)
	_, _, err = parsePage(raw, 1)
	assert.Error(t, err)
	require.NoError(t, refresh(ctx, store, true, now.Add(time.Hour), read))
	page, err = store.ListRockyAdvisories(db.RockyFilter{})
	require.NoError(t, err)
	assert.Len(t, page.Items, 1)
	assert.False(t, page.Feed.Failed)
}
