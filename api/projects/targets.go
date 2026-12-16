package projects

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/semaphoreui/semaphore/api/helpers"
	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/pkg/common_errors"
	"github.com/semaphoreui/semaphore/services/server"
)

type targetHost struct {
	ID   string   `json:"id"`
	Name string   `json:"name"`
	IP   string   `json:"ip"`
	VPC  string   `json:"vpc"`
	Tags []string `json:"tags"`
}

func (c *TaskController) GetTargets(w http.ResponseWriter, r *http.Request) {
	tpl := helpers.GetFromContext(r, "template").(db.Template)
	group := r.URL.Query().Get("group")
	for _, v := range tpl.SurveyVars {
		if v.Type != db.SurveyVarHosts {
			continue
		}
		for _, option := range v.Values {
			if option.Value != group {
				continue
			}
			groups, err := c.readTargets(r.Context(), tpl, strings.TrimPrefix(group, "account_"))
			if err != nil {
				helpers.WriteError(w, err)
				return
			}
			hosts, err := groups.targetHosts(group)
			if err != nil {
				w.WriteHeader(http.StatusUnprocessableEntity)
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			helpers.WriteJSON(w, http.StatusOK, hosts)
			return
		}
	}
	http.NotFound(w, r)
}

// Recheck membership at submission. A client must not be able to substitute
// a pattern, an account name, or hosts from different accounts.
func (c *TaskController) validateTargets(ctx context.Context, tpl db.Template, task db.Task) error {
	for _, v := range tpl.SurveyVars {
		if v.Type != db.SurveyVarHosts {
			continue
		}
		var answers, secrets map[string]json.RawMessage
		var selected string
		invalid := common_errors.NewValidationError("Choose hosts from one configured account and refresh the inventory")
		if json.Unmarshal([]byte(task.Environment), &answers) != nil || json.Unmarshal(answers[v.Name], &selected) != nil || selected == "" {
			return invalid
		}
		if task.Secret != "" {
			if json.Unmarshal([]byte(task.Secret), &secrets) != nil || secrets[v.Name] != nil {
				return invalid
			}
		}
		if task.InventoryID != nil && (tpl.InventoryID == nil || *task.InventoryID != *tpl.InventoryID) {
			return invalid
		}
		groups, err := c.readTargets(ctx, tpl, server.BCCAccount(v.Values, selected))
		if err != nil {
			return err
		}
		if !groups.containsSelection(v.Values, strings.Split(selected, ",")) {
			return invalid
		}
	}
	return nil
}

func (groups targetInventory) containsSelection(options []db.SurveyVarEnumValue, selected []string) bool {
	for _, option := range options {
		hosts, err := groups.targetHosts(option.Value)
		if err != nil {
			continue
		}
		ids := map[string]bool{}
		for _, h := range hosts {
			ids[h.ID] = true
		}
		if len(selected) > 0 && !slices.ContainsFunc(selected, func(id string) bool { return !ids[id] }) {
			return true
		}
	}
	return false
}

// Run only a trusted administrator mount, never arbitrary repository code.
func (c *TaskController) readTargets(ctx context.Context, tpl db.Template, account string) (targetInventory, error) {
	root := os.Getenv("SEMAPHORE_TARGET_ROOT")
	invalid := common_errors.NewValidationError("Cannot load target inventory")
	if tpl.App != db.AppAnsible || tpl.InventoryID == nil {
		return nil, invalid
	}
	inv, err := c.store.GetInventory(tpl.ProjectID, *tpl.InventoryID)
	if err != nil || inv.Type != db.InventoryFile {
		return nil, invalid
	}
	select {
	case c.previewSlots <- struct{}{}:
		defer func() { <-c.previewSlots }()
	default:
		return nil, common_errors.NewValidationError("Inventory is busy, retry shortly")
	}
	var raw []byte
	if inv.Inventory == server.BCCInventoryPath && server.BCCVariable(tpl) != nil {
		if account == "" {
			return nil, invalid
		}
		raw, err = server.ReadBCC(ctx, c.store, tpl.ProjectID, account)
	} else {
		if !filepath.IsAbs(root) {
			return nil, invalid
		}
		dir := filepath.Join(root, fmt.Sprint(inv.ProjectID), fmt.Sprint(inv.ID))
		raw, err = server.InventoryOutput(ctx, dir, []string{"cloud.py", "--list"}, nil)
	}
	if err != nil {
		return nil, invalid
	}
	var groups targetInventory
	if json.Unmarshal(raw, &groups) != nil {
		return nil, invalid
	}
	return groups, nil
}

type targetInventory map[string]struct {
	Hosts    []string                  `json:"hosts"`
	Children []string                  `json:"children"`
	Vars     map[string]map[string]any `json:"hostvars"`
}

func (groups targetInventory) targetHosts(group string) ([]targetHost, error) {
	literalHost := regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)
	if !strings.HasPrefix(group, "account_") || !literalHost.MatchString(group) {
		return nil, fmt.Errorf("invalid account")
	}
	members := func(key string) map[string]bool {
		seen, ids := map[string]bool{}, map[string]bool{}
		stack := []string{key}
		for len(stack) > 0 {
			n := len(stack) - 1
			k := stack[n]
			stack = stack[:n]
			if seen[k] {
				continue
			}
			seen[k] = true
			for _, id := range groups[k].Hosts {
				ids[id] = true
			}
			stack = append(stack, groups[k].Children...)
		}
		return ids
	}
	rows := map[string]*targetHost{}
	for id := range members(group) {
		if _, collision := groups[id]; collision || id == "all" || id == "ungrouped" || !literalHost.MatchString(id) {
			return nil, fmt.Errorf("ambiguous inventory name")
		}
		vars := groups["_meta"].Vars[id]
		field := func(keys ...string) string {
			for _, k := range keys {
				if s, ok := vars[k].(string); ok && s != "" {
					return s
				}
			}
			return ""
		}
		h := &targetHost{ID: id, Name: field("hostname", "name", "instance_name"), IP: field("ansible_host", "private_ip", "ip"), VPC: field("vpc_id", "vpc", "vpc_name"), Tags: []string{}}
		switch tags := vars["tags"].(type) {
		case map[string]any:
			for k, v := range tags {
				if s, ok := v.(string); ok {
					h.Tags = append(h.Tags, k+"="+s)
				}
			}
		case []any:
			for _, v := range tags {
				if s, ok := v.(string); ok {
					h.Tags = append(h.Tags, s)
				}
			}
		case string:
			h.Tags = append(h.Tags, tags)
		}
		rows[id] = h
	}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		if !strings.HasPrefix(key, "tag_") && !strings.HasPrefix(key, "vpc_") {
			continue
		}
		for id := range members(key) {
			if h := rows[id]; h != nil {
				if strings.HasPrefix(key, "tag_") {
					h.Tags = append(h.Tags, key)
				} else if h.VPC == "" {
					h.VPC = key
				}
			}
		}
	}
	result := make([]targetHost, 0, len(rows))
	for _, h := range rows {
		slices.Sort(h.Tags)
		result = append(result, *h)
	}
	slices.SortFunc(result, func(a, b targetHost) int { return strings.Compare(a.ID, b.ID) })
	return result, nil
}
