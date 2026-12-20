package tasks

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/semaphoreui/semaphore/services/assets"
	"github.com/semaphoreui/semaphore/services/bcc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAssetCapture(t *testing.T) {
	var saved map[string]assets.Observation
	job := LocalExecutor{preparedEnv: []string{"ANSIBLE_CALLBACK_PLUGINS=/existing", "OTHER=yes"}, assetCapture: &assetCapture{
		hosts: []bcc.Host{{Target: bcc.Target{Hostname: "web"}}},
		save:  func(m map[string]assets.Observation) error { saved = m; return nil },
	}}
	finish := job.startAssetCapture()
	dir := strings.TrimPrefix(job.preparedEnv[2], "SEMAPHORE_ASSET_DIR=")
	require.DirExists(t, dir)
	assert.FileExists(t, filepath.Join(dir, "semaphore_assets.py"))
	assert.Equal(t, "ANSIBLE_CALLBACK_PLUGINS=/existing:"+dir, job.preparedEnv[1])
	for _, h := range []string{"web", "other"} {
		path := filepath.Join(dir, fmt.Sprintf("%x.json", sha256.Sum256([]byte(h))))
		require.NoError(t, os.WriteFile(path, []byte(`{"ssh":"reachable","facts":{"os":"Rocky"}}`), 0600))
	}
	finish()
	require.Len(t, saved, 1)
	assert.Equal(t, "reachable", saved["web"].SSH)
	assert.NoDirExists(t, dir)
}
