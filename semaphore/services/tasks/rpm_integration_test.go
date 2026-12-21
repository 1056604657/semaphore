//go:build ansible_integration

package tasks

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/semaphoreui/semaphore/services/assets"
	"github.com/semaphoreui/semaphore/services/bcc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A mock callback bypasses Ansible's no_log censorship. Exercise the actual
// controller, role and capture plugin with a local inventory and a fixture RPM.
func TestPrivateRPMHandoff(t *testing.T) {
	lab := t.TempDir()
	t.Setenv("TMPDIR", lab)
	role, err := os.ReadFile("../../../ansible/roles/inspection/tasks/rpm.yml")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(lab, "rpm.yml"), role, 0600))
	require.NoError(t, os.WriteFile(filepath.Join(lab, "rpm"), []byte(`#!/bin/sh
test "$1" = "-qa" || exit 1
printf 'fixture-package\t2:1.2-3.el9\tx86_64\tRocky Linux\n'
`), 0700))
	require.NoError(t, os.WriteFile(filepath.Join(lab, "local.yml"), []byte(`- hosts: fixture
  connection: local
  gather_facts: false
  tasks:
    - ansible.builtin.setup:
        gather_subset: ["!all", min]
      tags: [semaphore_asset_setup]
    - ansible.builtin.include_tasks: rpm.yml
`), 0600))

	var saved map[string]assets.Observation
	job := LocalExecutor{preparedEnv: []string{ansibleCallbackPluginsEnv + "=" + filepath.Join(lab, "plugins")}, assetCapture: &assetCapture{
		hosts: []bcc.Host{{Target: bcc.Target{Hostname: "fixture"}}},
		save:  func(m map[string]assets.Observation) error { saved = m; return nil },
	}}
	finish := job.startAssetCapture()
	require.Len(t, job.preparedEnv, 3)
	dir := strings.TrimPrefix(job.preparedEnv[1], "SEMAPHORE_ASSET_DIR=")
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ansible-playbook", "-i", "fixture,", "local.yml")
	cmd.Dir = lab
	cmd.Env = append([]string{
		"PATH=" + lab + ":" + os.Getenv("PATH"), "PYTHONPATH=" + os.Getenv("PYTHONPATH"),
		"HOME=" + lab, "LANG=C.UTF-8", "ANSIBLE_REMOTE_TEMP=" + filepath.Join(lab, "tmp"),
	}, job.preparedEnv...)
	log, err := cmd.CombinedOutput()
	require.NoError(t, err, "%s", log)
	assert.Contains(t, string(log), "changed=0")
	assert.NotContains(t, string(log), "fixture-package")
	events, err := os.ReadFile(filepath.Join(dir, "events.ndjson"))
	require.NoError(t, err)
	assert.NotContains(t, string(events), "fixture-package")
	finish()
	assert.NoDirExists(t, dir)
	assert.Equal(t, []assets.Package{{Name: "fixture-package", Version: "2:1.2-3.el9", Arch: "x86_64", Vendor: "Rocky Linux"}}, saved["fixture"].Packages)
}

func TestDailyRPMHandoff(t *testing.T) {
	lab := t.TempDir()
	t.Setenv("TMPDIR", lab)
	t.Setenv("PATH", lab+":"+os.Getenv("PATH"))
	require.NoError(t, os.WriteFile(filepath.Join(lab, "rpm"), []byte("#!/bin/sh\nprintf 'testlib\\t1:2-3\\tx86_64\\tRocky Linux\\n'\n"), 0700))
	var saved map[string]assets.Observation
	job := LocalExecutor{assetCapture: &assetCapture{hosts: []bcc.Host{{Target: bcc.Target{Hostname: "fixture"}}}, save: func(data map[string]assets.Observation) error { saved = data; return nil }}}
	job.Inventory.Inventory = "managed:\n  hosts:\n    fixture:\n      ansible_connection: local\n"
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	// The connectivity role verifies the remote account. Model that one
	// command locally, while running the real repository play and callback.
	require.NoError(t, os.WriteFile(filepath.Join(lab, "id"), []byte("#!/bin/sh\nif [ \"$1\" = -un ]; then echo ansible; else exec /usr/bin/id \"$@\"; fi\n"), 0700))
	// The local CI host may run Debian. Model a Red Hat family machine
	// after setup, without changing the production role or passing survey vars.
	checkout := filepath.Join(lab, "repo")
	for _, sub := range []string{"playbooks", "roles"} {
		require.NoError(t, os.CopyFS(filepath.Join(checkout, sub), os.DirFS("../../../ansible/"+sub)))
	}
	main := filepath.Join(checkout, "roles/inspection/tasks/main.yml")
	role, err := os.ReadFile(main)
	require.NoError(t, err)
	fixture := strings.Replace(string(role), "- name: 读取系统标识", `- ansible.builtin.set_fact:
    ansible_facts: "{{ ansible_facts | combine({'os_family': 'RedHat'}) }}"
- name: 读取系统标识`, 1)
	require.NoError(t, os.WriteFile(main, []byte(fixture), 0600))
	require.NoError(t, job.collectDaily(ctx, "", checkout))
	require.NotNil(t, saved["fixture"].Facts)
	assert.NotEmpty(t, saved["fixture"].Facts.Arch)
	assert.NotEmpty(t, saved["fixture"].Facts.Kernel)
	assert.Equal(t, []assets.Package{{Name: "testlib", Arch: "x86_64", Version: "1:2-3", Vendor: "Rocky Linux"}}, saved["fixture"].Packages)
}
