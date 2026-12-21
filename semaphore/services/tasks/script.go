package tasks

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/pkg/task_logger"
	"github.com/semaphoreui/semaphore/services/batch"
	"github.com/semaphoreui/semaphore/services/bcc"
)

// Script runs deliberately bypass the repository, template variables, JWT,
// survey secrets, workflow outputs and autorun hooks of a standard play.
func (t *TaskRunner) runScript(username string) {
	fail := func(message string) {
		t.Log(message)
		if t.job.IsKilled() {
			t.SetStatus(task_logger.TaskStoppedStatus)
		} else {
			t.SetStatus(task_logger.TaskFailStatus)
		}
	}
	local, ok := t.job.(*LocalExecutor)
	if !ok || t.Task.UserID == nil {
		fail("Interactive local execution required")
		return
	}
	store := t.pool.store
	grant, ok := batch.Scope(store, t.Task.ProjectID, *t.Task.UserID)
	if !ok || grant.Template != t.Template.ID || grant.Inventory != t.Inventory.ID ||
		t.Inventory.SSHKeyID == nil || grant.Key != *t.Inventory.SSHKeyID || t.Inventory.SSHKey.Type != db.AccessKeySSH {
		fail("Check script permissions, inventory and SSH key")
		return
	}
	req, prior, err := batch.Read(store, t.Task)
	if err != nil || len(prior) > 0 {
		fail("Unavailable or previously started script")
		return
	}
	selected, err := bcc.Selection(t.Task, t.Template, t.Inventory, store)
	if err != nil || !slices.EqualFunc(selected, req.Targets, func(a, b bcc.Target) bool { b.Provider = ""; return a == b }) {
		fail("Script target mismatch")
		return
	}
	if err = t.prepareCloudInventory(); err != nil {
		fail("Cloud target verification failed. Refresh your selection.")
		return
	}
	claimed, err := store.ClaimScript(t.Task.ProjectID, t.Task.ID, time.Now().UnixMilli())
	if err != nil || !claimed {
		fail("Script expired or already dispatched")
		return
	}
	key, err := local.KeyInstaller.Install(t.Inventory.SSHKey, db.AccessKeyRoleAnsibleUser, t)
	if err != nil {
		fail("Cannot install SSH credential")
		return
	}
	defer key.Destroy()
	if key.SSHAgent == nil {
		fail("SSH agent unavailable")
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
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-stop:
			cancel()
		case <-ctx.Done():
		}
	}()
	t.SetStatus(task_logger.TaskRunningStatus)
	digest := req.Digest()
	rows := make([]db.HostAudit, len(selected))
	for i, h := range selected {
		rows[i] = db.HostAudit{
			TaskID: t.Task.ID, Index: i + 1, TemplateID: t.Template.ID, InventoryID: t.Inventory.ID,
			UserID: *t.Task.UserID, Actor: username, Playbook: "Bash · " + req.Name, Script: digest,
			Host: h.Hostname, IP: h.IP, Account: h.Account, Region: h.Region, Instance: h.ID,
			Started: time.Now().UnixMilli(), Outcome: "incomplete", Reason: "noEvents",
		}
	}
	completed := 0
	err = req.Run(ctx, key.SSHAgent.SocketFile, func(out batch.Output) error {
		row := &rows[out.Index-1]
		row.ExitCode = out.Code
		row.Outcome, row.Reason, row.Started, row.Finished = out.Status, "", out.Started, out.Finished
		if out.Code != nil && *out.Code == 124 {
			row.Reason = "timeout"
		}
		row.Steps = []db.HostStep{{At: out.Finished, Action: "ansible.builtin.command", Outcome: out.Status, Reason: row.Reason}}
		if saveErr := batch.Save(store, t.Task, out.Index, out); saveErr != nil {
			return saveErr
		}
		completed++
		t.Log(fmt.Sprintf("Bash · %d/%d · %s", completed, len(selected), out.Status))
		return nil
	})
	for i := range rows {
		if rows[i].Finished == 0 {
			rows[i].Finished = time.Now().UnixMilli()
			if local.IsKilled() {
				rows[i].Reason = "stopped"
			}
		}
	}
	if store.SaveHostAudit(t.Task.ProjectID, rows) != nil {
		fail("Host audit storage failed")
		return
	}
	if local.IsKilled() {
		t.SetStatus(task_logger.TaskStoppedStatus)
		return
	}
	if err != nil {
		fail("Batch failed or incomplete. Review host results.")
		return
	}
	t.SetStatus(task_logger.TaskSuccessStatus)
}
