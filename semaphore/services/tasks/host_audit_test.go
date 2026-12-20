package tasks

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/semaphoreui/semaphore/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHostAuditCloud(t *testing.T) {
	a := hostAuditCapture{cloud: true, rows: map[string]*db.HostAudit{
		"api": {Host: "api", IP: "192.0.2.1", Instance: "i-101"},
		"db":  {Host: "db"}, "web": {Host: "web"},
	}}
	dir := t.TempDir()
	events := `{"host":"api","ip":"192.0.2.99","at":1,"label":"ping","action":"ping","outcome":"ok"}
{"host":"api","at":2,"label":"secret-value","action":"redacted","outcome":"failed","reason":"redacted","msg":"secret-value"}
{"host":"api","at":3,"final":true,"outcome":"failed"}
{"host":"db","at":1,"action":"raw","outcome":"unreachable","reason":"refused"}
{"host":"db","at":3,"final":true,"outcome":"unreachable"}
{"host":"unexpected","at":1,"action":"ping","outcome":"ok"}`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "events.ndjson"), []byte(events), 0600))
	require.NoError(t, a.read(dir))
	rows := a.finish("abc123", false)
	require.Len(t, rows, 3)
	assert.Equal(t, "192.0.2.1", rows[0].IP)
	assert.Equal(t, "failed", rows[0].Outcome)
	assert.Equal(t, "redacted", rows[0].Reason)
	assert.Empty(t, rows[0].Steps[1].Label)
	assert.Equal(t, "refused", rows[1].Reason)
	assert.Equal(t, "unreachable", rows[1].Outcome)
	assert.Equal(t, "incomplete", rows[2].Outcome)
	assert.Equal(t, "noEvents", rows[2].Reason)
	assert.Equal(t, "abc123", rows[2].Commit)
}

func TestHostAuditNative(t *testing.T) {
	a := hostAuditCapture{rows: map[string]*db.HostAudit{}}
	dir := t.TempDir()
	path := filepath.Join(dir, "events.ndjson")
	require.NoError(t, os.WriteFile(path, []byte(`{"host":"web","ip":"192.0.2.3","at":2,"action":"ping","outcome":"ok"}`), 0600))
	require.NoError(t, a.read(dir))
	rows := a.finish("", true)
	require.Len(t, rows, 1)
	assert.Equal(t, "192.0.2.3", rows[0].IP)
	assert.Equal(t, "incomplete", rows[0].Outcome)
	assert.Equal(t, "stopped", rows[0].Reason)
	require.NoError(t, os.WriteFile(path, []byte("{"), 0600))
	assert.Error(t, a.read(dir))
}
