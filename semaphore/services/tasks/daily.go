package tasks

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/pkg/task_logger"
	"github.com/semaphoreui/semaphore/services/assets"
	"github.com/semaphoreui/semaphore/services/audit"
	"github.com/semaphoreui/semaphore/services/rocky"
	"github.com/semaphoreui/semaphore/util"
)

// A fixed, isolated play. Never execute project Git content, hooks, inventory
// variables, extra arguments or user-supplied commands on a timer.
const dailyPlay = `---
- name: Read-only RPM inventory
  hosts: managed
  gather_facts: false
  become: false
  tasks:
    - name: Read system identity
      ansible.builtin.setup:
        gather_subset: ["!all", "!min", distribution, architecture, kernel]
      tags: [semaphore_asset_setup]
    - name: Read installed packages
      ansible.builtin.command:
        argv:
          - rpm
          - -qa
          - --queryformat
          - '%{NAME}\t%{EPOCHNUM}:%{VERSION}-%{RELEASE}\t%{ARCH}\t%{VENDOR}\n'
      register: packages
      no_log: true
      changed_when: false
      failed_when: packages.rc != 0 or packages.stdout_lines | length == 0
      tags: [semaphore_asset_packages, semaphore_asset_vendor]
    - name: Save private manifest on the controller
      ansible.builtin.copy:
        content: "{{ packages.stdout }}"
        dest: "{{ lookup('ansible.builtin.env', 'SEMAPHORE_RPM_DIR') }}/{{ inventory_hostname | hash('sha256') }}.rpm.tsv"
        mode: "0600"
      delegate_to: localhost
      vars:
        ansible_connection: local
        ansible_python_interpreter: "{{ ansible_playbook_python }}"
      no_log: true
      changed_when: false
      tags: [semaphore_asset_packages]
`

func (p *TaskPool) AddDailyInspection(ctx context.Context, task db.Task, user db.User) (db.Task, error) {
	task.UserID = &user.ID
	if util.Config.IsUseRemoteRunner() || !rocky.AuthorizedInspection(p.store, task, nil) {
		return db.Task{}, db.ErrInvalidOperation
	}
	if rocky.ManualInspection(task) {
		ctx = audit.WithActor(ctx, audit.UserActor(user.ID, user.Username, "", ""))
		return p.addTask(ctx, audit.TriggerAPI, task, &user.ID, user.Username, task.ProjectID, false, nil)
	}
	ctx = audit.WithActor(ctx, audit.SystemActor(audit.ComponentScheduler))
	return p.addTask(ctx, audit.TriggerSchedule, task, &user.ID, user.Username, task.ProjectID, false, nil)
}

func (t *TaskRunner) runDailyInspection(username string) {
	local, ok := t.job.(*LocalExecutor)
	if !ok || !rocky.AuthorizedInspection(t.pool.store, t.Task, &t.Inventory) || t.Inventory.SSHKey.Type != db.AccessKeySSH || time.Since(t.Task.Created) > time.Hour {
		t.Log("Built-in inspection expired or authorization changed")
		t.SetStatus(task_logger.TaskFailStatus)
		return
	}
	if err := t.prepareCloudInventory(); err != nil {
		t.Log("Built-in inspection failed cloud target validation")
		t.SetStatus(task_logger.TaskFailStatus)
		return
	}
	key, err := local.KeyInstaller.Install(t.Inventory.SSHKey, db.AccessKeyRoleAnsibleUser, t)
	if err != nil {
		t.Log("Cannot install inspection credential")
		t.SetStatus(task_logger.TaskFailStatus)
		return
	}
	defer key.Destroy()
	if key.SSHAgent == nil || local.assetCapture == nil || local.assetCapture.save == nil {
		t.Log("Missing SSH agent or asset capture")
		t.SetStatus(task_logger.TaskFailStatus)
		return
	}
	local.mu.Lock()
	if local.terminationRequested {
		local.mu.Unlock()
		t.SetStatus(task_logger.TaskStoppedStatus)
		return
	}
	local.stopCh = make(chan struct{})
	stop := local.stopCh
	local.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Minute)
	defer cancel()
	go func() {
		select {
		case <-stop:
			cancel()
		case <-ctx.Done():
		}
	}()
	t.SetStatus(task_logger.TaskRunningStatus)
	t.Log("Read-only inspection: collecting system facts and installed RPM versions")
	finish := t.beginHostAudit(local, username)
	local.hostAudit.base.Playbook = "Built-in RPM inspection"
	err = local.collectDaily(ctx, key.SSHAgent.SocketFile)
	finish()
	switch {
	case local.IsKilled():
		t.SetStatus(task_logger.TaskStoppedStatus)
	case err != nil:
		t.Log("Inspection incomplete. Check host audit, SSH trust and RPM availability.")
		t.SetStatus(task_logger.TaskFailStatus)
	default:
		t.Log("RPM inventory saved")
		t.SetStatus(task_logger.TaskSuccessStatus)
	}
}

func (t *LocalExecutor) collectDaily(ctx context.Context, socket string) error {
	dir, err := os.MkdirTemp("", "semaphore-daily-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	for name, content := range map[string]string{"inventory.yml": t.Inventory.Inventory, "inspection.yml": dailyPlay, "ansible.cfg": "[defaults]\nretry_files_enabled = False\n"} {
		if err = os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
			return err
		}
	}
	t.preparedEnv = []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "LANG=C.UTF-8", "SSH_AUTH_SOCK=" + socket,
		"ANSIBLE_CONFIG=" + filepath.Join(dir, "ansible.cfg"), ansibleCallbackPluginsEnv + "=" + dir,
		"ANSIBLE_HOST_KEY_CHECKING=True", "ANSIBLE_SSH_ARGS=-F /dev/null -o StrictHostKeyChecking=yes -o UserKnownHostsFile=/etc/ssh/company_known_hosts -o BatchMode=yes -o ForwardAgent=no -o ControlMaster=no",
	}
	complete := false
	save := t.assetCapture.save
	t.assetCapture.save = func(m map[string]assets.Observation) error {
		e := save(m)
		complete = e == nil && len(m) == len(t.assetCapture.hosts)
		for _, o := range m {
			if len(o.Packages) == 0 || o.SSH != "reachable" {
				complete = false
			}
		}
		return e
	}
	finish := t.startAssetCapture()
	if !slices.ContainsFunc(t.preparedEnv, func(v string) bool { return strings.HasPrefix(v, "SEMAPHORE_RPM_DIR=/") }) {
		finish()
		return errors.New("private RPM capture unavailable")
	}
	cmd := exec.CommandContext(ctx, "ansible-playbook", "-i", "inventory.yml", "-f", "10", "inspection.yml")
	cmd.Dir = dir
	cmd.Env = t.preparedEnv
	err = cmd.Run()
	finish()
	if err != nil {
		return err
	}
	if !complete {
		return errors.New("incomplete inspection")
	}
	return nil
}
