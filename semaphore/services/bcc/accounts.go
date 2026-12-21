package bcc

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/semaphoreui/semaphore/db"
)

// SourceID is scoped to the current project. A display alias is not an identity.
func (a Account) SourceID() string { return fmt.Sprintf("%d/%s", a.KeyID, a.Region) }

type Directory struct {
	Revision    int                 `json:"revision"`
	Managed     []Account           `json:"managed"`
	Accounts    []Account           `json:"accounts"`
	Used        map[string][]string `json:"used"`
	Origins     map[string]string   `json:"-"`
	Invalid     []string            `json:"-"`
	Inventories []db.Inventory      `json:"-"`
}

func Accounts(store db.Store, project int) (Directory, error) {
	d := Directory{Managed: []Account{}, Accounts: []Account{}, Used: map[string][]string{}, Origins: map[string]string{}}
	raw, err := store.GetCloudState(project, "accounts")
	if err != nil {
		return d, err
	}
	d.Revision = raw.Revision
	if raw.Revision != 0 {
		if err = json.Unmarshal([]byte(raw.Payload), &d.Managed); err != nil {
			return d, err
		}
	}
	var q db.RetrieveQueryParams
	q.Ownership.WithoutOwnerOnly = true
	d.Inventories, err = store.GetInventories(project, q, []db.InventoryType{db.InventoryBCC})
	if err != nil {
		return d, err
	}
	slices.SortFunc(d.Inventories, func(a, b db.Inventory) int { return a.ID - b.ID })
	d.index()
	return d, nil
}

func (d *Directory) index() {
	seen := map[string]bool{}
	add := func(a Account, origin string) {
		id := a.SourceID()
		if !seen[id] {
			seen[id] = true
			d.Origins[id] = origin
			d.Accounts = append(d.Accounts, a)
		}
	}
	for _, a := range d.Managed {
		add(a, "BCC")
	}
	for _, inv := range d.Inventories {
		cfg, err := Parse(inv.Inventory)
		if err != nil {
			d.Invalid = append(d.Invalid, inv.Name)
			continue
		}
		for _, a := range cfg.Accounts {
			add(a, inv.Name)
		}
		for _, id := range cfg.SourceIDs {
			d.Used[id] = append(d.Used[id], inv.Name)
		}
	}
	for id, names := range d.Used {
		if !slices.ContainsFunc(d.Managed, func(a Account) bool { return id == a.SourceID() }) {
			d.Invalid = append(d.Invalid, names...)
		}
	}
}

func validateAccounts(accounts []Account) error {
	raw, err := json.Marshal(Config{Accounts: accounts, Concurrency: 10})
	if err != nil {
		return err
	}
	_, err = Parse(string(raw))
	return err
}

func (d Directory) Save(store db.Store, project int, managed []Account) error {
	if len(managed) > 0 {
		if err := validateAccounts(managed); err != nil {
			return err
		}
	}
	for _, a := range managed {
		if _, err := Credential(store, project, a.KeyID); err != nil {
			return err
		}
	}
	next := Directory{Managed: managed, Inventories: d.Inventories, Origins: map[string]string{}, Used: map[string][]string{}}
	next.index()
	if len(next.Accounts) > 0 {
		if err := validateAccounts(next.Accounts); err != nil {
			return err
		}
	}
	for id := range d.Used {
		if !slices.ContainsFunc(next.Managed, func(a Account) bool { return a.SourceID() == id }) {
			return errors.New("account is referenced by an inventory")
		}
	}
	raw, err := json.Marshal(managed)
	if err != nil {
		return err
	}
	return store.SaveCloudState(project, "accounts", db.AssetSnapshot{Revision: d.Revision, Payload: string(raw)}, nil, nil)
}

func (cfg Config) dynamic() bool { return cfg.All || len(cfg.SourceIDs) > 0 }

func (d Directory) Resolve(cfg Config) (Config, error) {
	if !cfg.dynamic() {
		return cfg, nil
	}
	available := d.Managed
	if cfg.All {
		available = d.Accounts
	}
	for _, a := range available {
		if cfg.All || slices.Contains(cfg.SourceIDs, a.SourceID()) {
			cfg.Accounts = append(cfg.Accounts, a)
		}
	}
	if !cfg.All && len(cfg.Accounts) != len(cfg.SourceIDs) {
		return Config{}, errors.New("missing or duplicate BCC account reference")
	}
	if err := validateAccounts(cfg.Accounts); err != nil {
		return Config{}, err
	}
	cfg.All = false
	cfg.SourceIDs = nil
	return cfg, nil
}

func Resolve(store KeyStore, inv db.Inventory) (Config, error) {
	return resolve(store, inv, false)
}

// Editing a static inventory into a dynamic one removes its inline sources.
// Validate against the resulting directory, avoiding self-references.
func ResolveEdit(store db.Store, inv db.Inventory) (Config, error) {
	return resolve(store, inv, true)
}

func resolve(store KeyStore, inv db.Inventory, editing bool) (Config, error) {
	cfg, err := Parse(inv.Inventory)
	if err != nil || !cfg.dynamic() {
		return cfg, err
	}
	s, ok := store.(db.Store)
	if !ok {
		return Config{}, db.ErrInvalidOperation
	}
	d, err := Accounts(s, inv.ProjectID)
	if err != nil {
		return Config{}, err
	}
	if editing && inv.ID != 0 && cfg.All {
		remaining := slices.DeleteFunc(d.Inventories, func(i db.Inventory) bool { return i.ID == inv.ID })
		d = Directory{Managed: d.Managed, Inventories: remaining, Origins: map[string]string{}, Used: map[string][]string{}}
		d.index()
	}
	return d.Resolve(cfg)
}

// For project reporting use unique labels even if two independent legacy
// inventories chose the same local alias for different credentials.
func (d Directory) ProjectConfig() Config {
	cfg := Config{Concurrency: 10}
	used := map[string]bool{}
	for _, a := range d.Accounts {
		for used[a.Name+"/"+a.Region] {
			a.Name = fmt.Sprintf("%s #%d", strings.TrimSpace(a.Name), a.KeyID)
		}
		used[a.Name+"/"+a.Region] = true
		cfg.Accounts = append(cfg.Accounts, a)
	}
	return cfg
}
