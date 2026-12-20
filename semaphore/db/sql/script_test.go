package sql

import (
	"testing"

	"github.com/semaphoreui/semaphore/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestScriptRecords(t *testing.T) {
	before := "2.20.23.ops5"
	d := InitConfigCreateTestStoreAt(&before)
	p, err := d.CreateProject(db.Project{Name: "Batch"})
	require.NoError(t, err)
	require.NoError(t, db.Migrate(d, nil))
	require.NoError(t, d.SaveScriptRecord(p.ID, 3, db.ScriptRecord{Slot: 0, Ciphertext: "sealed"}, 200))
	claimed, err := d.ClaimScript(p.ID, 3, 199)
	require.NoError(t, err)
	assert.True(t, claimed)
	claimed, err = d.ClaimScript(p.ID, 3, 199)
	require.NoError(t, err)
	assert.False(t, claimed)
	r := db.ScriptRecord{Slot: 1, Ciphertext: "sealed"}
	require.NoError(t, d.SaveScriptRecord(p.ID, 1, r, 200))
	require.Error(t, d.SaveScriptRecord(p.ID, 1, r, 200))
	rows, err := d.ScriptRecords(p.ID, 1, 199)
	require.NoError(t, err)
	assert.Equal(t, []db.ScriptRecord{r}, rows)
	require.NoError(t, d.SaveScriptRecord(p.ID, 1, db.ScriptRecord{Slot: 0, Ciphertext: "request"}, 200))
	require.NoError(t, d.SaveScriptRecord(p.ID, 1, db.ScriptRecord{Slot: 3, Ciphertext: "finished first"}, 200))
	rows, err = d.ScriptRecords(p.ID, 1, 199, 0, 3)
	require.NoError(t, err)
	require.Len(t, rows, 2)
	assert.Equal(t, 0, rows[0].Slot)
	assert.Equal(t, r, rows[1])
	for _, v := range [][3]int{{p.ID + 1, 1, 199}, {p.ID, 2, 199}, {p.ID, 1, 200}} {
		rows, err = d.ScriptRecords(v[0], v[1], int64(v[2]))
		require.NoError(t, err)
		assert.Empty(t, rows)
	}
	require.NoError(t, d.DeleteExpiredScripts(200))
	rows, err = d.ScriptRecords(p.ID, 1, 0)
	require.NoError(t, err)
	assert.Empty(t, rows)
}
