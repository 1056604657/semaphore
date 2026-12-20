package tasks

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/semaphoreui/semaphore/db"
)

// BCC rows are seeded from verified instance identities, never from playbook
// output. For native inventories Ansible supplies the inventory alias.
type hostAuditCapture struct {
	base           db.HostAudit
	rows           map[string]*db.HostAudit
	cloud, partial bool
}

func (t *TaskRunner) beginHostAudit(local *LocalExecutor, username string) func() {
	var params db.AnsibleTaskParams
	_ = t.Task.ExtractParams(&params)
	playbook := t.Task.Playbook
	if playbook == "" {
		playbook = t.Template.Playbook
	}
	a := &hostAuditCapture{base: db.HostAudit{
		TaskID: t.Task.ID, TemplateID: t.Template.ID, InventoryID: t.Inventory.ID,
		Actor: username, Playbook: playbook, Check: params.DryRun, Started: time.Now().UnixMilli(),
	}, rows: map[string]*db.HostAudit{}}
	if t.Task.UserID != nil {
		a.base.UserID = *t.Task.UserID
	}
	if local.assetCapture != nil {
		a.cloud = true
		for _, h := range local.assetCapture.hosts {
			row := a.base
			row.Host, row.IP, row.Instance, row.Account, row.Region = h.Hostname, h.IP, h.ID, h.Account, h.Region
			a.rows[h.Hostname] = &row
		}
	}
	local.hostAudit = a
	return func() {
		commit := ""
		if hash := local.Task.CommitHash; hash != nil && len(*hash) <= 64 {
			commit = *hash
		}
		rows := a.finish(commit, local.IsKilled())
		if err := t.pool.store.SaveHostAudit(t.Task.ProjectID, rows); err != nil {
			t.Log("Host audit storage failed. Check database health.")
		}
	}
}

type hostEvent struct {
	db.HostStep
	Host  string `json:"host"`
	IP    string `json:"ip"`
	Final bool   `json:"final"`
}

func (a *hostAuditCapture) read(dir string) error {
	path := filepath.Join(dir, "events.ndjson")
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	const maxBytes = 32 << 20
	if !info.Mode().IsRegular() || info.Size() > maxBytes {
		return errors.New("invalid callback stream")
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	scanner := bufio.NewScanner(io.LimitReader(file, maxBytes))
	module := regexp.MustCompile(`^[A-Za-z0-9_.]{1,96}$`)
	for scanner.Scan() {
		var e hostEvent
		if err = json.Unmarshal(scanner.Bytes(), &e); err != nil {
			return err
		}
		if e.Host == "" || len(e.Host) > 255 || strings.IndexFunc(e.Host, unicode.IsControl) >= 0 || e.At <= 0 {
			return errors.New("invalid host event")
		}
		h := a.rows[e.Host]
		if h == nil {
			if a.cloud {
				continue
			}
			if len(a.rows) >= 10000 {
				return errors.New("too many host events")
			}
			row := a.base
			row.Host = e.Host
			h = &row
			a.rows[e.Host] = h
		}
		if !a.cloud && h.IP == "" {
			for _, raw := range []string{e.IP, e.Host} {
				if ip, err := netip.ParseAddr(raw); err == nil && ip.Zone() == "" {
					h.IP = ip.String()
					break
				}
			}
		}
		if e.Final {
			if !slices.Contains([]string{"ok", "changed", "failed", "unreachable", "skipped", "recovered"}, e.Outcome) {
				return errors.New("invalid recap")
			}
			h.Outcome = e.Outcome
			continue
		}
		if len(h.Steps) >= 2000 || !slices.Contains([]string{"ok", "changed", "failed", "unreachable", "skipped", "ignored"}, e.Outcome) {
			return errors.New("invalid step")
		}
		if !module.MatchString(e.Action) {
			e.Action = "other"
		}
		if !slices.Contains([]string{
			"scope", "login", "identity", "ping", "setup", "release", "load", "filesystems",
			"services", "kernels", "packages", "summary", "failedUnits", "timeSync", "disk",
			"usage", "threshold",
		}, e.Label) {
			e.Label = ""
		}
		if !slices.Contains([]string{"redacted", "timeout", "identity", "auth", "refused", "network", "assert", "module"}, e.Reason) {
			e.Reason = ""
		}
		h.Steps = append(h.Steps, e.HostStep)
	}
	return scanner.Err()
}

func (a *hostAuditCapture) finish(commit string, killed bool) []db.HostAudit {
	if len(a.rows) == 0 {
		row := a.base
		a.rows[""] = &row
	}
	rows := make([]db.HostAudit, 0, len(a.rows))
	end := time.Now().UnixMilli()
	for _, h := range a.rows {
		h.Commit, h.Finished = commit, end
		if a.partial || h.Outcome == "" || len(h.Steps) == 0 {
			h.Outcome, h.Reason = "incomplete", "noRecap"
			if killed {
				h.Reason = "stopped"
			} else if len(h.Steps) == 0 {
				h.Reason = "noEvents"
			}
		} else if h.Outcome == "failed" || h.Outcome == "unreachable" || h.Outcome == "recovered" {
			for i := len(h.Steps) - 1; i >= 0; i-- {
				step := h.Steps[i]
				if step.Outcome == h.Outcome || h.Outcome == "recovered" && slices.Contains([]string{"failed", "unreachable", "ignored"}, step.Outcome) {
					h.Reason = step.Reason
					break
				}
			}
		}
		rows = append(rows, *h)
	}
	slices.SortFunc(rows, func(x, y db.HostAudit) int { return strings.Compare(x.Host, y.Host) })
	for i := range rows {
		rows[i].Index = i + 1
	}
	return rows
}

// Append to the asset callback's class so each host result is observed once.
// Only fixed reason codes cross the boundary, even for failed modules.
const auditCallback = `
    def emit(self, **event):
        import time
        event["at"] = int(time.time() * 1000)
        path = os.path.join(os.environ["SEMAPHORE_ASSET_DIR"], "events.ndjson")
        with open(path, "a", opener=lambda p, f: os.open(p, f, 0o600)) as stream:
            stream.write(json.dumps(event) + "\n")

    def audit(self, result, outcome):
        task = result._task
        data = result._result
        action = str(task.action)
        hidden = task.no_log or data.get("_ansible_no_log")
        reason = ""
        label = ""
        if hidden:
            action = "redacted"
            reason = "redacted"
        else:
            for tag in task.tags:
                for prefix in ("semaphore_asset_", "semaphore_audit_"):
                    if tag.startswith(prefix):
                        label = tag[len(prefix):]
            if outcome in ("failed", "ignored", "unreachable"):
                reason = "network" if outcome == "unreachable" else "module"
                if action.split(".")[-1] == "assert":
                    reason = "assert"
                msg = str(data.get("msg", "")).lower()
                for needle, category in (("host key verification", "identity"),
                                         ("permission denied", "auth"),
                                         ("timed out", "timeout"),
                                         ("connection refused", "refused")):
                    if needle in msg:
                        reason = category
                        break
        host = result._host
        import ipaddress
        try:
            ip = str(ipaddress.ip_address(str(host.vars.get("ansible_host", ""))))
        except ValueError:
            ip = ""
        self.emit(host=host.get_name(), ip=ip,
                  action=action, label=label, outcome=outcome, reason=reason,
                  delegated=bool(task.delegate_to))

    def v2_runner_on_failed(self, result, ignore_errors=False):
        self.audit(result, "ignored" if ignore_errors else "failed")

    def v2_runner_on_skipped(self, result):
        self.audit(result, "skipped")

    def v2_playbook_on_stats(self, stats):
        for host in stats.processed:
            s = stats.summarize(host)
            outcome = "ok"
            for key, status in (("unreachable", "unreachable"), ("failures", "failed"),
                                ("rescued", "recovered"), ("ignored", "recovered"),
                                ("changed", "changed")):
                if s.get(key):
                    outcome = status
                    break
            if outcome == "ok" and not s.get("ok"):
                outcome = "skipped"
            self.emit(host=host, final=True, outcome=outcome)
`
