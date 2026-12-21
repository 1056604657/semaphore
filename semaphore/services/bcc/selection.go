package bcc

import (
	"encoding/json"
	"errors"

	"github.com/semaphoreui/semaphore/db"
	"gopkg.in/yaml.v3"
)

func CheckTemplate(tpl db.Template) error {
	var p db.AnsibleTemplateParams
	var args []string
	if tpl.App != db.AppAnsible || tpl.FillParams(&p) != nil || !p.AllowOverrideLimit || p.AllowOverrideInventory || tpl.AllowOverrideArgsInTask || (tpl.Arguments != nil && (json.Unmarshal([]byte(*tpl.Arguments), &args) != nil || len(args) > 0)) {
		return errors.New("BCC requires an Ansible template with Limit enabled, a fixed inventory and no CLI arguments")
	}
	return nil
}

// Validate before enqueue and again at dispatch. Never use browser-supplied
// addresses as an inventory without an exact match in fresh project results.
func Selection(task db.Task, tpl db.Template, inv db.Inventory, store KeyStore) ([]Target, error) {
	if err := CheckTemplate(tpl); err != nil {
		return nil, err
	}
	cfg, err := Resolve(store, inv)
	if err != nil {
		return nil, err
	}
	if cfg.Demo {
		return nil, errors.New("demo hosts are preview only")
	}
	var params struct {
		Limit   []string `json:"limit"`
		Targets []Target `json:"bcc_targets"`
	}
	if tpl.InventoryID == nil || *tpl.InventoryID != inv.ID || inv.Type != db.InventoryBCC || inv.ProjectID != tpl.ProjectID || task.ExtractParams(&params) != nil || len(params.Targets) == 0 || len(params.Targets) > 1000 || len(params.Targets) != len(params.Limit) {
		return nil, errors.New("select 1–1000 BCC hosts from the template inventory")
	}
	names := map[string]bool{}
	for i, h := range params.Targets {
		if h.Provider != "" && h.Provider != "bcc" {
			return nil, errors.New("this inventory only accepts BCC targets")
		}
		params.Targets[i].Provider = ""
		if h.Hostname == "" || names[h.Hostname] || h.Hostname != params.Limit[i] {
			return nil, errors.New("BCC limit does not match selection")
		}
		names[h.Hostname] = true
	}
	if _, err := selectedSources(cfg, params.Targets); err != nil {
		return nil, err
	}
	return params.Targets, nil
}

func Inventory(targets []Target, result Result) (string, error) {
	if result.Demo || len(targets) == 0 {
		return "", errors.New("no live BCC targets selected")
	}
	current := map[Target]bool{}
	for _, h := range result.Hosts {
		if h.Blocked == "" {
			current[h.Target] = true
		}
	}
	hosts := map[string]map[string]string{}
	for _, h := range targets {
		if !current[h] {
			return "", errors.New("BCC instance changed, unavailable or no longer authorized. Refresh targets and retry")
		}
		hosts[h.Hostname] = map[string]string{"ansible_host": h.IP, "ansible_user": "ansible"}
	}
	data, err := yaml.Marshal(map[string]any{"managed": map[string]any{"hosts": hosts}})
	return string(data), err
}

// Authorized rechecks interactive task permissions after a queue delay.
// Unattended runs have no operator to confirm this host selection.
func Authorized(store db.Store, task db.Task) bool {
	if task.UserID == nil {
		return false
	}
	user, err := store.GetUser(*task.UserID)
	if err != nil {
		return false
	}
	if user.Admin {
		return true
	}
	member, err := store.GetProjectMember(task.ProjectID, user.ID)
	if err != nil {
		return false
	}
	grants, err := store.GetTemplatePermission(task.ProjectID, task.TemplateID, user.ID)
	if err != nil {
		return false
	}
	for _, role := range member.Roles {
		grants |= role.Permissions
	}
	for _, mapped := range member.MappedRoles {
		grants |= mapped.RolePermissions
	}
	const required = db.CanReadProject | db.CanRunProjectTasks
	return grants&required == required
}
