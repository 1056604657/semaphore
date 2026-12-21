package tasks

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/services/assets"
	"github.com/semaphoreui/semaphore/services/bcc"
)

type assetCapture struct {
	hosts []bcc.Host
	save  func(map[string]assets.Observation) error
}

func (t *TaskRunner) configureAssetCapture(local *LocalExecutor, inv db.Inventory, targets []bcc.Target, result bcc.Result, playbook string) {
	selected := map[bcc.Target]bool{}
	for _, target := range targets {
		selected[target] = true
	}
	var hosts []bcc.Host
	for _, host := range result.Hosts {
		if selected[host.Target] && host.Blocked == "" {
			hosts = append(hosts, host)
		}
	}
	at := time.Now().UTC()
	local.assetCapture = &assetCapture{hosts: hosts}
	switch filepath.Base(playbook) {
	case "connectivity.yml", "inspection.yml":
	default:
		return
	}
	local.assetCapture.save = func(data map[string]assets.Observation) error {
		return assets.Record(t.pool.store, inv, t.Task, bcc.Result{Hosts: hosts, VerifiedAccounts: result.VerifiedAccounts}, at, data)
	}
}

// Local Ansible runs receive a per-run notification plugin. Never
// parse stdout, which can contain secrets, translated messages and ANSI codes.
func (t *LocalExecutor) startAssetCapture() func() {
	dir, err := os.MkdirTemp("", "semaphore-assets-")
	if err != nil {
		t.Log("Cannot prepare asset capture")
		return func() {}
	}
	source := assetCallback + auditCallback
	if t.assetCapture != nil && t.assetCapture.save != nil {
		source += "\n    capture_assets = True\n"
	}
	if os.WriteFile(filepath.Join(dir, "semaphore_assets.py"), []byte(source), 0600) != nil {
		os.RemoveAll(dir)
		t.Log("Cannot install asset callback")
		return func() {}
	}
	path := t.ansibleCallbackPlugins(t.preparedEnv, dir)
	env := make([]string, 0, len(t.preparedEnv)+2)
	for _, v := range t.preparedEnv {
		if !strings.HasPrefix(v, ansibleCallbackPluginsEnv+"=") && !strings.HasPrefix(v, "SEMAPHORE_ASSET_DIR=") &&
			!strings.HasPrefix(v, "SEMAPHORE_RPM_DIR=") {
			env = append(env, v)
		}
	}
	t.preparedEnv = append(env, ansibleCallbackPluginsEnv+"="+path, "SEMAPHORE_ASSET_DIR="+dir)
	rpmDir := ""
	if t.assetCapture != nil && t.assetCapture.save != nil {
		rpmDir = dir
	}
	t.preparedEnv = append(t.preparedEnv, "SEMAPHORE_RPM_DIR="+rpmDir)
	return func() {
		defer os.RemoveAll(dir)
		if t.hostAudit != nil {
			if err := t.hostAudit.read(dir); err != nil {
				t.hostAudit.partial = true
				t.Log("Host audit callback incomplete")
			}
		}
		if t.assetCapture == nil || t.assetCapture.save == nil {
			return
		}
		data := map[string]assets.Observation{}
		for _, h := range t.assetCapture.hosts {
			o, err := readObservation(dir, h.Hostname)
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				t.Log("Invalid asset observation skipped")
				continue
			}
			if o.SSH == "reachable" && o.Facts != nil {
				pkgs, readErr := readRPM(dir, h.Hostname)
				switch {
				case readErr == nil:
					o.Packages = pkgs
				case !os.IsNotExist(readErr):
					o.Packages = nil
					t.Log("Invalid RPM inventory. Recollect packages before reviewing advisories.")
				}
			}
			data[h.Hostname] = o
		}
		if len(data) != 0 && t.assetCapture.save(data) != nil {
			t.Log("Cannot save asset observations")
		}
	}
}

func readObservation(dir, host string) (assets.Observation, error) {
	var o assets.Observation
	path := filepath.Join(dir, fmt.Sprintf("%x.json", sha256.Sum256([]byte(host))))
	info, err := os.Lstat(path)
	if err != nil {
		return o, err
	}
	const limit = 4 << 20
	if !info.Mode().IsRegular() || info.Size() > limit {
		return o, fmt.Errorf("invalid observation file")
	}
	f, err := os.Open(path)
	if err != nil {
		return o, err
	}
	defer f.Close()
	dec := json.NewDecoder(io.LimitReader(f, limit))
	dec.DisallowUnknownFields()
	if err = dec.Decode(&o); err != nil {
		return o, err
	}
	if o.SSH != "reachable" && o.SSH != "unreachable" {
		return o, fmt.Errorf("invalid SSH state")
	}
	return o, nil
}

// Notification plugins without CALLBACK_NEEDS_ENABLED are auto-loaded from
// the task-specific path, preserving the user's existing enabled callbacks.
const assetCallback = `
import hashlib
import json
import os
from ansible.plugins.callback import CallbackBase


class CallbackModule(CallbackBase):
    CALLBACK_VERSION = 2.0
    CALLBACK_TYPE = "notification"
    CALLBACK_NAME = "semaphore_assets"
    CALLBACK_NEEDS_ENABLED = False

    def __init__(self, *args, **kwargs):
        super().__init__(*args, **kwargs)
        self.rows = {}

    capture_assets = False

    def write(self, result, **values):
        host = result._host.get_name()
        row = self.rows.setdefault(host, {})
        row.update(values)
        name = hashlib.sha256(host.encode()).hexdigest() + ".json"
        path = os.path.join(os.environ["SEMAPHORE_ASSET_DIR"], name)
        with open(path + ".tmp", "w", opener=lambda p, f: os.open(p, f, 0o600)) as out:
            json.dump(row, out)
        os.replace(path + ".tmp", path)

    def v2_runner_on_unreachable(self, result):
        self.audit(result, 'unreachable')
        if self.capture_assets and result._task.action.split(".")[-1] in ("raw", "ping", "setup"):
            self.write(result, ssh="unreachable")

    def v2_runner_on_ok(self, result):
        self.audit(result, 'changed' if result._result.get('changed') else 'ok')
        if not self.capture_assets:
            return
        action = result._task.action.split(".")[-1]
        tags = result._task.tags
        data = result._result
        if action == "ping" and "semaphore_asset_ping" in tags and data.get("ping") == "pong":
            self.write(result, ssh="reachable")
        facts = data.get("ansible_facts") or {}
        if action == "setup" and "semaphore_asset_setup" in tags and facts.get("ansible_distribution"):
            values = {"os": facts["ansible_distribution"],
                      "version": facts.get("ansible_distribution_version", ""),
                      "arch": facts.get("ansible_architecture", ""),
                      "kernel": facts.get("ansible_kernel", "")}
            for m in facts.get("ansible_mounts", []):
                if m.get("mount") == "/" and m.get("size_total") and "size_available" in m:
                    values["root_percent"] = round(100 * (1 - m["size_available"] / m["size_total"]))
            self.write(result, ssh="reachable", facts=values)
        if action == "command" and "semaphore_asset_disk" in tags and "-Pk" in data.get("cmd", []):
            values = self.rows.get(result._host.get_name(), {}).get("facts")
            for line in data.get("stdout_lines", []):
                fields = line.split()
                if values and len(fields) == 6 and fields[-1] == "/" and fields[4].endswith("%"):
                    percent = fields[4][:-1]
                    if percent.isdigit():
                        values["root_percent"] = int(percent)
                        self.write(result, facts=values)
        if action == "package_facts" and "semaphore_asset_packages" in tags and "packages" in facts:
            packages = []
            for name, versions in sorted(facts["packages"].items()):
                for v in versions:
                    epoch = str(v.get("epoch") or 0)
                    if epoch in ("None", "(none)"):
                        epoch = "0"
                    version = "{}:{}-{}".format(epoch, v["version"], v["release"])
                    packages.append({"name": name, "version": version, "arch": v["arch"]})
            self.write(result, ssh="reachable", packages=packages)
        if action == "command" and "semaphore_asset_vendor" in tags and data.get("rc") == 0:
            packages = self.rows.get(result._host.get_name(), {}).get("packages")
            if packages:
                vendors = {}
                for line in data.get("stdout_lines", []):
                    parts = line.split("\t")
                    if len(parts) == 4:
                        vendors[tuple(parts[:3])] = parts[3][:128]
                for pkg in packages:
                    pkg["vendor"] = vendors.get((pkg["name"], pkg["version"], pkg["arch"]), "")
                self.write(result, packages=packages)
`
