package assets

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/services/bcc"
)

// The project stores a single shard per credential and region. Inventories
// project these shards into their own account aliases and SSH scopes.
type Fleet map[string]Snapshot

func label(a bcc.Account) string { return a.Name + " / " + a.Region }

func (f Fleet) View(cfg bcc.Config) Snapshot {
	s := Snapshot{Rows: map[string]*Asset{}, Sources: len(cfg.Accounts), SyncTimes: map[string]*time.Time{}}
	for _, acc := range cfg.Accounts {
		part := f[acc.SourceID()]
		s.SyncTimes[label(acc)] = part.Synced
		if part.Synced != nil && (s.Synced == nil || part.Synced.After(*s.Synced)) {
			s.Synced = part.Synced
		}
		if len(part.Failed) > 0 || part.Synced == nil {
			s.Failed = append(s.Failed, label(acc))
		}
		for k, h := range part.Rows {
			a := *h
			a.Account = acc.Name
			s.Rows[k] = &a
		}
	}
	return s
}

func (s Snapshot) Current(source string, now time.Time) bool {
	at := s.Synced
	if s.SyncTimes != nil {
		at = s.SyncTimes[source]
	}
	return at != nil && !at.After(now) && now.Sub(*at) <= 24*time.Hour && !slices.Contains(s.Failed, source)
}

func LoadFleet(store db.Store, project int) (Fleet, db.AssetSnapshot, error) {
	f := Fleet{}
	raw, err := store.GetCloudState(project, "assets")
	if err != nil {
		return nil, raw, err
	}
	if raw.Revision > 0 {
		err = json.Unmarshal([]byte(raw.Payload), &f)
		return f, raw, err
	}
	d, err := bcc.Accounts(store, project)
	if err != nil {
		return nil, raw, err
	}
	for _, inv := range d.Inventories {
		cfg, e := bcc.Parse(inv.Inventory)
		if e != nil || len(cfg.Accounts) == 0 {
			continue
		}
		old, _, e := load(store, inv, cfg)
		if e != nil {
			return nil, raw, e
		}
		f.importLegacy(inv.ID, cfg, old)
	}
	return f, raw, nil
}

func newer(a, b *time.Time) bool { return a != nil && (b == nil || a.After(*b)) }

// Legacy snapshots can have newer cloud status in one inventory and newer
// RPM evidence in another. Merge the two timestamps independently.
func (f Fleet) importLegacy(inv int, cfg bcc.Config, old Snapshot) {
	for _, acc := range cfg.Accounts {
		id := acc.SourceID()
		part := f[id]
		if part.Rows == nil {
			part.Rows = map[string]*Asset{}
		}
		latest := newer(old.Synced, part.Synced)
		failed := slices.Contains(old.Failed, label(acc))
		if latest {
			part.Synced = old.Synced
			part.Failed = nil
			if failed {
				part.Failed = []string{label(acc)}
			}
			for _, a := range part.Rows {
				if !a.Seen.After(*old.Synced) {
					a.State = "missing"
					if failed {
						a.State = "unknown"
					}
				}
			}
		}
		for oldKey, h := range old.Rows {
			if h.Account != acc.Name || h.Region != acc.Region || oldKey != legacyKey(cfg, h.Target) {
				continue
			}
			k := key(cfg, h.Target)
			a := part.Rows[k]
			if a == nil {
				a = &Asset{}
				part.Rows[k] = a
			}
			if latest || h.Seen.After(a.Seen) {
				a.Host, a.Seen, a.State = h.Host, h.Seen, h.State
				if !latest && part.Synced != nil && h.Seen.Before(*part.Synced) {
					a.State = "missing"
					if len(part.Failed) > 0 {
						a.State = "unknown"
					}
				}
			}
			if newer(h.Checked, a.Checked) {
				a.Checked, a.SSH = h.Checked, h.SSH
			}
			if newer(h.Inspected, a.Inspected) {
				a.Inspected, a.Facts = h.Inspected, h.Facts
			}
			if newer(h.PackageTime, a.PackageTime) {
				a.PackageTask, a.PackageCount, a.PackageTime = h.PackageTask, h.PackageCount, h.PackageTime
				a.legacyInventory, a.legacyKey = inv, oldKey
			}
			a.History = append(a.History, h.History...)
			slices.SortStableFunc(a.History, func(x, y Event) int { return y.At.Compare(x.At) })
			if len(a.History) > 20 {
				a.History = a.History[:20]
			}
		}
		f[id] = part
	}
}

func Packages(store db.AssetStore, inv db.Inventory, k string, h *Asset) (string, error) {
	if h.legacyInventory != 0 {
		return store.GetAssetPackages(inv.ProjectID, h.legacyInventory, h.legacyKey, h.PackageTask)
	}
	if cloud, ok := store.(db.CloudStore); ok {
		return cloud.GetCloudPackages(inv.ProjectID, k, h.PackageTask)
	}
	return store.GetAssetPackages(inv.ProjectID, inv.ID, k, h.PackageTask)
}

func update(store db.Store, project int, inv *db.Inventory, merge func(Fleet, map[string]db.CloudPackages) error) (Fleet, error) {
	for range 4 {
		f, raw, err := LoadFleet(store, project)
		if err != nil {
			return nil, err
		}
		packages := map[string]db.CloudPackages{}
		if raw.Revision == 0 {
			for _, part := range f {
				for k, h := range part.Rows {
					if h.legacyInventory == 0 || h.PackageTask == 0 {
						continue
					}
					data, e := store.GetAssetPackages(project, h.legacyInventory, h.legacyKey, h.PackageTask)
					if errors.Is(e, db.ErrNotFound) {
						h.PackageTask, h.PackageCount, h.PackageTime = 0, 0, nil
						continue
					}
					if e != nil {
						return nil, e
					}
					packages[k] = db.CloudPackages{TaskID: h.PackageTask, Payload: data}
					h.legacyInventory = 0
				}
			}
		}
		if err = merge(f, packages); err != nil {
			return nil, err
		}
		body, err := json.Marshal(f)
		if err != nil {
			return nil, err
		}
		raw.Payload = string(body)
		err = store.SaveCloudState(project, "assets", raw, inv, packages)
		if !errors.Is(err, db.AssetConflict{}) {
			return f, err
		}
	}
	return nil, db.AssetConflict{}
}

func syncFleet(ctx context.Context, store db.Store, project int, inv *db.Inventory, cfg bcc.Config, decrypt bcc.Decryptor, user int) (Snapshot, error) {
	at := time.Now().UTC()
	result := bcc.DiscoverConfig(ctx, cfg, project, store, decrypt)
	if err := ctx.Err(); err != nil {
		return Snapshot{}, err
	}
	f, err := update(store, project, inv, func(f Fleet, _ map[string]db.CloudPackages) error {
		for _, acc := range cfg.Accounts {
			id := acc.SourceID()
			part := f[id]
			if part.Synced != nil && !at.After(*part.Synced) {
				continue
			}
			if part.Rows == nil {
				part.Rows = map[string]*Asset{}
			}
			for _, a := range part.Rows {
				a.Account = acc.Name
			}
			r := bcc.Result{Total: 1}
			if slices.Contains(result.Failed, label(acc)) {
				r.Failed = []string{label(acc)}
			}
			for _, h := range result.Hosts {
				if h.Account == acc.Name && h.Region == acc.Region {
					r.Hosts = append(r.Hosts, h)
				}
			}
			if e := reconcile(&part, cfg, r, at, user); e != nil {
				return e
			}
			f[id] = part
		}
		return nil
	})
	return f.View(cfg), err
}

func SyncProject(ctx context.Context, store db.Store, project int, decrypt bcc.Decryptor, user int) (Snapshot, error) {
	d, err := bcc.Accounts(store, project)
	if err != nil {
		return Snapshot{}, err
	}
	if len(d.Accounts) == 0 {
		return Snapshot{}, db.ErrInvalidOperation
	}
	s, err := syncFleet(ctx, store, project, nil, d.ProjectConfig(), decrypt, user)
	s.Failed = append(s.Failed, d.Invalid...)
	return s, err
}

// Preserve legacy RPM evidence before its source inventory can be edited
// or deleted. New projects and already migrated projects need no work here.
func Preserve(store db.Store, inv db.Inventory) error {
	if inv.Type != db.InventoryBCC {
		return nil
	}
	state, err := store.GetCloudState(inv.ProjectID, "assets")
	if err != nil || state.Revision > 0 {
		return err
	}
	raw, err := store.GetAssetSnapshot(inv.ProjectID, inv.ID)
	if err != nil || raw.Revision == 0 {
		return err
	}
	_, err = update(store, inv.ProjectID, &inv, func(Fleet, map[string]db.CloudPackages) error { return nil })
	return err
}

// PackageSummary reports snapshot availability only. Rocky review separately
// verifies the OS, package contents and advisory coverage for each host.
type PackageSummary struct {
	Hosts   int        `json:"hosts"`
	Sources int        `json:"sources"`
	Missing int        `json:"missing"`
	Fresh   int        `json:"fresh"`
	Latest  *time.Time `json:"latest,omitempty"`
}

func (s Snapshot) PackageSummary(now time.Time) PackageSummary {
	summary := PackageSummary{Sources: s.Sources, Latest: s.Synced}
	for source := range s.SyncTimes {
		if !s.Current(source, now) {
			summary.Missing++
		}
	}
	for _, h := range s.Rows {
		summary.Hosts++
		if h.Inspected != nil && (summary.Latest == nil || h.Inspected.After(*summary.Latest)) {
			summary.Latest = h.Inspected
		}
		if h.State == "current" && h.Blocked == "" && h.Status == "Running" &&
			h.SSH == "reachable" && h.PackageCount > 0 && h.PackageTask != 0 &&
			h.PackageTime != nil && h.Inspected != nil && h.PackageTime.Equal(*h.Inspected) &&
			!h.PackageTime.After(now) && now.Sub(*h.PackageTime) <= 24*time.Hour &&
			s.Current(h.Account+" / "+h.Region, now) {
			summary.Fresh++
		}
	}
	return summary
}
