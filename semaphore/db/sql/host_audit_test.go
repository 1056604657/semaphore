package sql

import (
	"testing"

	"github.com/semaphoreui/semaphore/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHostAuditRead(t *testing.T) {
	before := "2.20.21.ops3"
	d := InitConfigCreateTestStoreAt(&before)
	p, err := d.CreateProject(db.Project{Name: "Audit"})
	require.NoError(t, err)
	inv, err := d.CreateInventory(db.Inventory{ProjectID: p.ID, Type: db.InventoryBCC, Name: "Previous", Inventory: `{"demo":true}`})
	require.NoError(t, err)
	require.NoError(t, d.SaveAssetSnapshot(inv, db.AssetSnapshot{Payload: "previous"}, nil, 0))
	require.NoError(t, db.Migrate(d, nil))
	snap, err := d.GetAssetSnapshot(p.ID, inv.ID)
	require.NoError(t, err)
	assert.Equal(t, "previous", snap.Payload)
	var rows []db.HostAudit
	for i := 1; i <= 28; i++ {
		row := db.HostAudit{
			Index: i, TaskID: 23, Host: "web_a", Actor: "Operator",
			Instance: "i-101", IP: "192.0.2.1", Started: 100, Outcome: "ok",
			Steps: []db.HostStep{{At: 102, Action: "ping", Outcome: "ok"}},
		}
		if i == 1 {
			row.Outcome = "failed"
			row.Steps[0].Outcome = "failed"
		}
		rows = append(rows, row)
	}
	require.NoError(t, d.SaveHostAudit(p.ID, rows))
	require.Error(t, d.SaveHostAudit(p.ID, []db.HostAudit{{TaskID: 99, Index: 1, Outcome: "ok"}, rows[0]}))
	_, err = d.GetHostAudit(p.ID, 99, 1)
	require.ErrorIs(t, err, db.ErrNotFound)
	h, err := d.GetHostAudit(p.ID, 23, 1)
	require.NoError(t, err)
	require.Len(t, h.Steps, 1)
	assert.Equal(t, "failed", h.Steps[0].Outcome)
	_, err = d.GetHostAudit(p.ID+1, 23, 1)
	require.ErrorIs(t, err, db.ErrNotFound)
	for _, tc := range []struct {
		name  string
		f     db.HostAuditFilter
		count int
	}{
		{"first", db.HostAuditFilter{}, 25}, {"next", db.HostAuditFilter{Offset: 25}, 3},
		{"failed", db.HostAuditFilter{Outcome: "failed", TaskID: 23, Instance: "i-101", From: 100, Until: 101, Search: "operator"}, 1},
		{"other", db.HostAuditFilter{Instance: "i-102"}, 0}, {"task", db.HostAuditFilter{TaskID: 24}, 0},
		{"literal", db.HostAuditFilter{Search: "%"}, 0}, {"ip", db.HostAuditFilter{Search: "192.0.2."}, 25},
		{"before", db.HostAuditFilter{Until: 100}, 0}, {"after", db.HostAuditFilter{From: 101}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page, e := d.ListHostAudit(p.ID, tc.f)
			require.NoError(t, e)
			require.Len(t, page.Items, tc.count)
			if tc.count > 0 {
				assert.Equal(t, 27, page.Counts["ok"])
				assert.Equal(t, 1, page.Counts["failed"])
				assert.Empty(t, page.Items[0].Steps)
				assert.Equal(t, 1, page.Items[0].Count)
			}
		})
	}
	page, err := d.ListHostAudit(p.ID+1, db.HostAuditFilter{})
	require.NoError(t, err)
	assert.Empty(t, page.Items)
}
