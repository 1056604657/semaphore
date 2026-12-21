// Package assets keeps BCC observations separate from facts gathered by Ansible.
package assets

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/services/bcc"
)

type Facts struct {
	OS          string `json:"os,omitempty"`
	Version     string `json:"version,omitempty"`
	Arch        string `json:"arch,omitempty"`
	Kernel      string `json:"kernel,omitempty"`
	RootPercent *int   `json:"root_percent,omitempty"`
}

type Package struct {
	Name    string `json:"name"`
	Vendor  string `json:"vendor,omitempty"`
	Version string `json:"version"`
	Arch    string `json:"arch"`
}

type Observation struct {
	SSH      string    `json:"ssh"`
	Facts    *Facts    `json:"facts,omitempty"`
	Packages []Package `json:"packages,omitempty"`
}

type Event struct {
	At     time.Time `json:"at"`
	Kind   string    `json:"kind"`
	Task   int       `json:"task,omitempty"`
	User   int       `json:"user,omitempty"`
	Fields []string  `json:"fields,omitempty"`
}

type Asset struct {
	legacyInventory int
	legacyKey       string
	bcc.Host
	Seen         time.Time  `json:"seen"`
	State        string     `json:"state"`
	SSH          string     `json:"ssh,omitempty"`
	Checked      *time.Time `json:"checked,omitempty"`
	Facts        *Facts     `json:"facts,omitempty"`
	Inspected    *time.Time `json:"inspected,omitempty"`
	PackageTask  int        `json:"package_task,omitempty"`
	PackageCount int        `json:"package_count"`
	PackageTime  *time.Time `json:"package_time,omitempty"`
	History      []Event    `json:"history"`
}

type Snapshot struct {
	SyncTimes map[string]*time.Time `json:"sync_times,omitempty"`
	Demo      bool                  `json:"demo"`
	Synced    *time.Time            `json:"synced,omitempty"`
	Failed    []string              `json:"failed"`
	Sources   int                   `json:"sources"`
	Rows      map[string]*Asset     `json:"rows"`
	Bindings  string                `json:"bindings,omitempty"`
}

func (a *Asset) record(e Event) {
	a.History = append([]Event{e}, a.History...)
	if len(a.History) > 20 {
		a.History = a.History[:20]
	}
}

func digest(v any) string {
	raw, _ := json.Marshal(v)
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

func source(cfg bcc.Config, t bcc.Target) (bcc.Account, bool) {
	for _, a := range cfg.Accounts {
		if t.Provider == "" && a.Name == t.Account && a.Region == t.Region {
			return a, true
		}
	}
	return bcc.Account{}, false
}
func key(cfg bcc.Config, t bcc.Target) string {
	if cfg.Demo {
		return legacyKey(cfg, t)
	}
	a, ok := source(cfg, t)
	if !ok {
		return ""
	}
	return digest([]any{"bcc", a.KeyID, a.Region, t.ID})
}
func legacyKey(cfg bcc.Config, t bcc.Target) string {
	id := 0
	if !cfg.Demo {
		i := slices.IndexFunc(cfg.Accounts, func(a bcc.Account) bool { return a.Name == t.Account && a.Region == t.Region })
		if i < 0 || t.Provider != "" {
			return ""
		}
		id = cfg.Accounts[i].KeyID
	}
	return digest([]any{cfg.Demo, t.Provider, id, t.Account, t.Region, t.ID})
}

func load(store db.AssetStore, inv db.Inventory, cfg bcc.Config) (Snapshot, db.AssetSnapshot, error) {
	raw, err := store.GetAssetSnapshot(inv.ProjectID, inv.ID)
	var s Snapshot
	if err != nil {
		return s, raw, err
	}
	if raw.Revision > 0 {
		if err = json.Unmarshal([]byte(raw.Payload), &s); err != nil {
			return s, raw, err
		}
	}
	if s.Rows == nil {
		s.Rows = map[string]*Asset{}
	}
	s.Demo = cfg.Demo
	bindings := digest([]any{cfg.Demo, cfg.Accounts})
	if s.Bindings != bindings {
		s.Bindings = bindings
		s.Synced = nil
		s.Failed = nil
		s.Sources = len(cfg.Accounts)
		for k, a := range s.Rows {
			if k != legacyKey(cfg, a.Target) {
				delete(s.Rows, k)
			}
		}
	}
	return s, raw, nil
}

func Read(store db.Store, inv db.Inventory) (Snapshot, error) {
	cfg, err := bcc.Resolve(store, inv)
	if err != nil || inv.Type != db.InventoryBCC {
		return Snapshot{}, db.ErrInvalidOperation
	}
	if !cfg.Demo {
		f, _, err := LoadFleet(store, inv.ProjectID)
		return f.View(cfg), err
	}
	s, _, err := load(store, inv, cfg)
	return s, err
}

func modify(store db.AssetStore, inv db.Inventory, cfg bcc.Config, taskID int, merge func(*Snapshot, map[string]string) error) (Snapshot, error) {
	for range 4 {
		s, raw, err := load(store, inv, cfg)
		if err != nil {
			return Snapshot{}, err
		}
		packages := make(map[string]string)
		if err = merge(&s, packages); err != nil {
			return Snapshot{}, err
		}
		data, err := json.Marshal(s)
		if err != nil {
			return Snapshot{}, err
		}
		raw.Payload = string(data)
		err = store.SaveAssetSnapshot(inv, raw, packages, taskID)
		if !errors.Is(err, db.AssetConflict{}) {
			return s, err
		}
	}
	return Snapshot{}, db.AssetConflict{}
}

func (s *Snapshot) observe(k string, h bcc.Host, at time.Time, user int) *Asset {
	a := s.Rows[k]
	if a == nil {
		a = &Asset{}
		s.Rows[k] = a
		a.record(Event{At: at, Kind: "added", User: user})
	} else {
		if a.Seen.After(at) {
			return a
		}
		fields := []string{}
		if a.Hostname != h.Hostname {
			fields = append(fields, "hostname")
		}
		if a.IP != h.IP {
			fields = append(fields, "ip")
		}
		if a.Status != h.Status {
			fields = append(fields, "status")
		}
		if a.CPU != h.CPU || a.MemoryGB != h.MemoryGB || a.Spec != h.Spec {
			fields = append(fields, "size")
		}
		if a.State != "current" {
			fields = append(fields, "restored")
		}
		if len(fields) > 0 {
			a.record(Event{At: at, Kind: "changed", Fields: fields, User: user})
		}
	}
	a.State = "current"
	a.Host = h
	a.Seen = at
	return a
}

func reconcile(s *Snapshot, cfg bcc.Config, r bcc.Result, at time.Time, user int) error {
	if s.Synced != nil && !at.After(*s.Synced) {
		return db.AssetConflict{}
	}
	seen := map[string]bool{}
	for _, h := range r.Hosts {
		k := key(cfg, h.Target)
		if k == "" || h.ID == "" || seen[k] {
			return errors.New("incomplete or ambiguous BCC identity")
		}
		seen[k] = true
		s.observe(k, h, at, user)
	}
	for k, a := range s.Rows {
		if seen[k] || a.Seen.After(at) {
			continue
		}
		state := "missing"
		if slices.Contains(r.Failed, a.Account+" / "+a.Region) {
			state = "unknown"
		}
		if state != a.State {
			a.State = state
			a.record(Event{At: at, Kind: state, User: user})
		}
	}
	s.Synced = &at
	s.Sources = r.Total
	s.Failed = r.Failed
	return nil
}

func Sync(ctx context.Context, store db.Store, inv db.Inventory, decrypt bcc.Decryptor, user int) (Snapshot, error) {
	cfg, err := bcc.Resolve(store, inv)
	if err != nil || inv.Type != db.InventoryBCC {
		return Snapshot{}, db.ErrInvalidOperation
	}
	if !cfg.Demo {
		return syncFleet(ctx, store, inv.ProjectID, &inv, cfg, decrypt, user)
	}
	at := time.Now().UTC()
	result, err := bcc.Discover(ctx, inv, store, decrypt)
	if err != nil {
		return Snapshot{}, err
	}
	if err = ctx.Err(); err != nil {
		return Snapshot{}, err
	}
	if cfg.Demo {
		result = result.WithPreviewClouds()
		for i := range result.Hosts {
			h := &result.Hosts[i]
			h.CPU = []int{2, 4, 8, 16}[i%4]
			h.MemoryGB = h.CPU * 4
			h.Zone = h.Region + "-a"
		}
	}
	return modify(store, inv, cfg, 0, func(s *Snapshot, _ map[string]string) error {
		return reconcile(s, cfg, result, at, user)
	})
}

// Import only observations for the exact targets verified by the task runner.
// A partial task is not an inventory sync: other assets retain their state.
func Record(store db.Store, inv db.Inventory, task db.Task, verified bcc.Result, at time.Time, observations map[string]Observation) error {
	cfg, err := bcc.Resolve(store, inv)
	if err != nil || cfg.Demo || inv.Type != db.InventoryBCC || task.ProjectID != inv.ProjectID || task.UserID == nil {
		return db.ErrInvalidOperation
	}
	_, err = update(store, inv.ProjectID, &inv, func(f Fleet, packages map[string]db.CloudPackages) error {
		for _, h := range verified.Hosts {
			o, ok := observations[h.Hostname]
			if !ok || h.Blocked != "" || h.ID == "" {
				continue
			}
			k := key(cfg, h.Target)
			if k == "" {
				return db.ErrInvalidOperation
			}
			acc, _ := source(cfg, h.Target)
			if !slices.Contains(verified.VerifiedAccounts, acc) {
				return db.ErrInvalidOperation
			}
			s := f[acc.SourceID()]
			if s.Rows == nil {
				s.Rows = map[string]*Asset{}
				f[acc.SourceID()] = s
			}
			a := s.Rows[k]
			if a == nil || s.Synced == nil || s.Synced.Before(at) {
				a = s.observe(k, h, at, *task.UserID)
			}
			if a.Checked != nil && !at.After(*a.Checked) {
				continue
			}
			a.SSH = o.SSH
			a.Checked = &at
			event := Event{At: at, Task: task.ID, User: *task.UserID, Kind: o.SSH}
			if o.Facts != nil && o.SSH == "reachable" {
				a.Facts = o.Facts
				a.Inspected = &at
				event.Kind = "inspection"
			}
			if o.Packages != nil && o.SSH == "reachable" {
				data, err := json.Marshal(o.Packages)
				if err != nil {
					return err
				}
				packages[k] = db.CloudPackages{TaskID: task.ID, Payload: string(data)}
				a.PackageTask = task.ID
				a.PackageCount = len(o.Packages)
				a.PackageTime = &at
			}
			a.record(event)
		}
		return nil
	})
	return err
}
