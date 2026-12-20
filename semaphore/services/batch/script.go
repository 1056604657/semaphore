// Package batch handles interactive script runs. The public task contains only
// target metadata and a digest. Script bodies and output never enter Params.
package batch

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/services/bcc"
	"github.com/semaphoreui/semaphore/util"
)

const Marker = "script_sha256"

type Grant struct {
	Project   int   `json:"project_id"`
	Template  int   `json:"template_id"`
	Inventory int   `json:"inventory_id"`
	Key       int   `json:"ssh_key_id"`
	Users     []int `json:"user_ids,omitempty"`
}

// No grant is implied by project membership, template permissions or admin.
func Scope(store db.Store, project, user int) (Grant, bool) {
	var grants []Grant
	if util.Config.AccessKeyEncryption == "" || json.Unmarshal([]byte(os.Getenv("SEMAPHORE_SCRIPT_GRANTS")), &grants) != nil {
		return Grant{}, false
	}
	for _, g := range grants {
		if g.Project != project || !slices.Contains(g.Users, user) || g.Key <= 0 {
			continue
		}
		g.Users = nil
		task := db.Task{ProjectID: project, TemplateID: g.Template, UserID: &user}
		if !bcc.Authorized(store, task) {
			continue
		}
		tpl, err := store.GetTemplate(project, g.Template)
		if err != nil || tpl.Type != db.TemplateTask || tpl.InventoryID == nil || *tpl.InventoryID != g.Inventory || tpl.RunnerTag != nil || bcc.CheckTemplate(tpl) != nil {
			continue
		}
		inv, err := store.GetInventory(project, g.Inventory)
		if err == nil && inv.Type == db.InventoryBCC && inv.SSHKeyID != nil && *inv.SSHKeyID == g.Key && inv.RunnerTag == nil && inv.BecomeKeyID == nil {
			return g, true
		}
	}
	return Grant{}, false
}

type Request struct {
	Name        string       `json:"name"`
	Body        string       `json:"body"`
	Targets     []bcc.Target `json:"targets"`
	Concurrency int          `json:"concurrency"`
	Timeout     int          `json:"timeout"`
	Continue    bool         `json:"continue_on_error"`
	Confirmed   bool         `json:"confirmed"`
}

func (s Request) Digest() string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s.Body))) }

func (s Request) Task(g Grant, user int) (db.Task, error) {
	if !s.Confirmed || strings.TrimSpace(s.Name) == "" || len(s.Name) > 128 || strings.IndexFunc(s.Name, unicode.IsControl) >= 0 ||
		len(s.Body) > 65536 || !utf8.ValidString(s.Body) || strings.TrimSpace(s.Body) == "" || strings.ContainsRune(s.Body, 0) ||
		len(s.Targets) < 1 || len(s.Targets) > 500 || s.Concurrency < 1 || s.Concurrency > 20 || s.Timeout < 5 || s.Timeout > 1800 {
		return db.Task{}, errors.New("invalid script settings")
	}
	names := make([]string, 0, len(s.Targets))
	ips := map[string]bool{}
	for _, h := range s.Targets {
		ip, err := netip.ParseAddr(h.IP)
		if err != nil || !ip.Is4() || !ip.IsPrivate() || ips[h.IP] ||
			len(h.Hostname) > 255 || len(h.ID) > 255 || h.ID == "" ||
			h.Hostname == "" || strings.IndexFunc(h.Hostname, unicode.IsControl) >= 0 {
			return db.Task{}, errors.New("invalid target")
		}
		names = append(names, h.Hostname)
		ips[h.IP] = true
	}
	return db.Task{
		TemplateID: g.Template, ProjectID: g.Project, UserID: &user, Message: s.Name,
		Playbook: "batch-script.yml",
		Params:   db.MapStringAnyField{Marker: s.Digest(), "limit": names, "bcc_targets": s.Targets},
	}, nil
}

type Output struct {
	Index     int    `json:"index"`
	Status    string `json:"status"`
	Code      *int   `json:"code"`
	Stdout    string `json:"stdout"`
	Stderr    string `json:"stderr"`
	Truncated bool   `json:"truncated"`
	Started   int64  `json:"started"`
	Finished  int64  `json:"finished"`
}

type envelope struct {
	Project, Task, User, Slot int
	Data                      json.RawMessage
}

func Save(store db.ScriptStore, task db.Task, slot int, data any) error {
	key := util.Config.AccessKeyEncryption
	if key == "" || task.UserID == nil {
		return errors.New("missing script key or owner")
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	plain, err := json.Marshal(envelope{task.ProjectID, task.ID, *task.UserID, slot, raw})
	if err != nil {
		return err
	}
	ciphertext, err := util.EncryptAESGCM(plain, key)
	if err != nil {
		return err
	}
	return store.SaveScriptRecord(task.ProjectID, task.ID, db.ScriptRecord{Slot: slot, Ciphertext: ciphertext}, task.Created.Add(7*24*time.Hour).UnixMilli())
}

func Read(store db.ScriptStore, task db.Task, seen ...int) (s Request, outputs []Output, err error) {
	records, err := store.ScriptRecords(task.ProjectID, task.ID, time.Now().UnixMilli(), seen...)
	if err != nil {
		return
	}
	key := util.Config.AccessKeyEncryption
	if key == "" || task.UserID == nil || len(records) == 0 || records[0].Slot != 0 {
		err = db.ErrNotFound
		return
	}
	for _, r := range records {
		var e envelope
		plain, decErr := util.DecryptAESGCM(r.Ciphertext, key)
		if decErr != nil || json.Unmarshal(plain, &e) != nil || e.Project != task.ProjectID || e.Task != task.ID || e.User != *task.UserID || e.Slot != r.Slot {
			err = errors.New("invalid script record")
			return
		}
		if e.Slot == 0 {
			if json.Unmarshal(e.Data, &s) != nil || task.Params[Marker] != s.Digest() {
				err = errors.New("script mismatch")
				return
			}
		} else {
			var out Output
			if json.Unmarshal(e.Data, &out) != nil || out.Index != r.Slot || out.Index > len(s.Targets) {
				err = errors.New("invalid output")
				return
			}
			outputs = append(outputs, out)
		}
	}
	return
}
