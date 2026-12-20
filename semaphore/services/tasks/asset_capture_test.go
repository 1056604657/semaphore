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
	assert.Contains(t, job.preparedEnv, "SEMAPHORE_RPM_DIR="+dir)
	path := filepath.Join(dir, fmt.Sprintf("%x.rpm.tsv", sha256.Sum256([]byte("web"))))
	require.NoError(t, os.WriteFile(path, []byte("pkg\t2:1.0-2.el9\tx86_64\tRocky Linux"), 0600))
	finish()
	assert.Equal(t, []assets.Package{{Name: "pkg", Version: "2:1.0-2.el9", Arch: "x86_64", Vendor: "Rocky Linux"}}, saved["web"].Packages)
	require.Len(t, saved, 1)
	assert.Equal(t, "reachable", saved["web"].SSH)
	assert.NoDirExists(t, dir)
}

func TestRPMRejectsIncompleteOrExposedManifest(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, fmt.Sprintf("%x.rpm.tsv", sha256.Sum256([]byte("web"))))
	line := "pkg\t0:1-2\tnoarch\tRocky Linux\n"
	for _, manifest := range []string{"", line + "pkg\t0:1", line + "\t1\tnoarch\tvendor", line + "bad\x00" + line} {
		require.NoError(t, os.WriteFile(path, []byte(manifest), 0600))
		packages, err := readRPM(dir, "web")
		require.Error(t, err)
		assert.Empty(t, packages)
	}
	require.NoError(t, os.WriteFile(path, []byte(line), 0600))
	require.NoError(t, os.Chmod(path, 0644))
	_, err := readRPM(dir, "web")
	require.Error(t, err)
	require.NoError(t, os.Rename(path, path+".file"))
	require.NoError(t, os.Chmod(path+".file", 0600))
	require.NoError(t, os.Symlink(path+".file", path))
	_, err = readRPM(dir, "web")
	require.Error(t, err)
}
