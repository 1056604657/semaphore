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
	"github.com/semaphoreui/semaphore/db_lib"
	"github.com/semaphoreui/semaphore/pkg/task_logger"
	"github.com/semaphoreui/semaphore/services/assets"
	"github.com/semaphoreui/semaphore/services/audit"
	"github.com/semaphoreui/semaphore/services/rocky"
	"github.com/semaphoreui/semaphore/util"
)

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
	repo, err := rocky.InspectionRepository(t.pool.store, t.Task, t.Template, t.Inventory)
	if !ok || err != nil || t.Inventory.SSHKey.Type != db.AccessKeySSH || time.Since(t.Task.Created) > time.Hour {
		t.Log("RPM collection expired or authorization changed")
		t.SetStatus(task_logger.TaskFailStatus)
		return
	}
	if err = t.pool.encryptionService.DeserializeSecret(&repo.SSHKey); err != nil {
		t.Log("Cannot load RPM repository credential")
		t.SetStatus(task_logger.TaskFailStatus)
		return
	}
	checkout, cleanup, err := local.checkoutRPM(repo)
	if err != nil {
		t.Log("Cannot fetch playbooks/inspection.yml. Check the repository, branch and read access.")
		t.SetStatus(task_logger.TaskFailStatus)
		return
	}
	defer cleanup()
	if local.IsKilled() {
		t.SetStatus(task_logger.TaskStoppedStatus)
		return
	}
	// A plan may have been revoked while the checkout was in progress.
	if !rocky.AuthorizedInspection(t.pool.store, t.Task, &t.Inventory) {
		t.Log("RPM authorization changed")
		t.SetStatus(task_logger.TaskFailStatus)
		return
	}
	if err := t.prepareCloudInventory(); err != nil {
		t.Log("RPM collection failed cloud target validation")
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
	t.Log("Running " + rocky.SystemCheckPlaybook + " from the configured repository")
	finish := t.beginHostAudit(local, username)
	err = local.collectDaily(ctx, key.SSHAgent.SocketFile, checkout)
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

// Use a private checkout so parallel tasks cannot change the playbook after
// recording its commit. Never fall back to a cached copy on a failed fetch.
func (t *LocalExecutor) checkoutRPM(source db.Repository) (string, func(), error) {
	root := util.Config.GetProjectTmpDir(source.ProjectID)
	if err := checkTmpDir(root); err != nil {
		return "", nil, err
	}
	dir, err := os.MkdirTemp(root, "rpm-repo-")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	repo := db_lib.GitRepository{Repository: source, TemplateID: t.Template.ID, Logger: t.Logger,
		Client: db_lib.CreateDefaultGitClient(t.KeyInstaller), ShallowClone: true, TmpDirName: filepath.Base(dir)}
	if err = repo.Clone(); err != nil {
		cleanup()
		return "", nil, err
	}
	hash, err := repo.GetLastCommitHash()
	if err != nil || hash == "" {
		cleanup()
		return "", nil, errors.New("missing RPM repository commit")
	}
	message, _ := repo.GetLastCommitMessage()
	t.SetCommit(hash, message)
	for _, name := range []string{"playbooks", rocky.SystemCheckPlaybook} {
		info, e := os.Lstat(filepath.Join(dir, name))
		if e != nil || name == "playbooks" && !info.IsDir() || name == rocky.SystemCheckPlaybook && !info.Mode().IsRegular() {
			cleanup()
			return "", nil, errors.New("invalid RPM playbook path")
		}
	}
	return dir, cleanup, nil
}

func (t *LocalExecutor) collectDaily(ctx context.Context, socket, checkout string) error {
	dir, err := os.MkdirTemp("", "semaphore-daily-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	for name, content := range map[string]string{"inventory.yml": t.Inventory.Inventory, "ansible.cfg": "[defaults]\nretry_files_enabled = False\n"} {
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
	cmd := exec.CommandContext(ctx, "ansible-playbook", "-i", "inventory.yml", "-f", "10", "--limit", "managed", filepath.Join(checkout, rocky.SystemCheckPlaybook))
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
