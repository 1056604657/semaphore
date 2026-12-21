package rocky

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/services/assets"
	"github.com/semaphoreui/semaphore/services/bcc"
)

type Evidence struct {
	Name      string `json:"name"`
	Arch      string `json:"arch"`
	Installed string `json:"installed"`
	Fixed     string `json:"fixed"`
	State     string `json:"state"`
}
type Host struct {
	Inventory string     `json:"inventory"`
	Hostname  string     `json:"hostname"`
	IP        string     `json:"ip"`
	Account   string     `json:"account"`
	Region    string     `json:"region"`
	ID        string     `json:"id"`
	OS        string     `json:"os"`
	Kernel    string     `json:"kernel"`
	At        *time.Time `json:"at"`
	Task      int        `json:"task"`
	State     string     `json:"state"`
	Reason    string     `json:"reason"`
	Evidence  []Evidence `json:"evidence"`
}
type Report struct {
	At      time.Time `json:"at"`
	Rows    []Host    `json:"rows"`
	Sources int       `json:"sources"`
	Missing []string  `json:"missing"`
}
type fixIndex map[string]db.RockyFix

func indexFixes(a db.RockyAdvisory) fixIndex {
	fixes := fixIndex{}
	for _, pkg := range a.Fixes {
		k := pkg.Name + "/" + pkg.Arch
		if old, ok := fixes[k]; ok && old.Version != pkg.Version {
			pkg.Version = ""
		}
		fixes[k] = pkg
	}
	return fixes
}

// This is an advisory-level patch baseline, not proof of exploitability.
// Never equate an absent or ambiguous package inventory with a patched system.
func assess(store db.AssetStore, inv db.Inventory, key string, h *assets.Asset, a db.RockyAdvisory, fixes fixIndex, now time.Time) Host {
	row, _, packages := loadHost(store, inv, key, h, &a, now)
	if row.Reason != "" {
		return row
	}
	return assessPackages(row, packages, fixes)
}

func loadHost(store db.AssetStore, inv db.Inventory, key string, h *assets.Asset, a *db.RockyAdvisory, now time.Time) (Host, int, []assets.Package) {
	row := Host{Inventory: inv.Name, Hostname: h.Hostname, IP: h.IP, ID: h.ID, Account: h.Account, Region: h.Region,
		At: h.PackageTime, Task: h.PackageTask, State: "review", Evidence: []Evidence{}}
	if h.Facts != nil {
		row.OS = h.Facts.OS + " " + h.Facts.Version
		row.Kernel = h.Facts.Kernel
	}
	switch {
	case h.State != "current" || h.Blocked != "" || h.Status != "Running":
		row.Reason = "offline"
	case h.SSH != "reachable":
		row.Reason = "unreachable"
	case h.Facts == nil || h.Inspected == nil || h.Facts.Arch == "":
		row.Reason = "noFacts"
	case !strings.EqualFold(h.Facts.OS, "Rocky") && !strings.EqualFold(h.Facts.OS, "Rocky Linux"):
		row.Reason = "unconfirmed"
	case h.PackageTask == 0 || h.PackageCount == 0 || h.PackageTime == nil:
		row.Reason = "noRPM"
	case now.Sub(*h.PackageTime) > 24*time.Hour || h.PackageTime.After(now) || !h.PackageTime.Equal(*h.Inspected):
		row.Reason = "stale"
	case a != nil && (a.Incomplete || len(a.Fixes) == 0):
		row.Reason = "noFix"
	}
	if row.Reason != "" {
		return row, 0, nil
	}
	major, _, _ := strings.Cut(h.Facts.Version, ".")
	n, err := strconv.Atoi(major)
	if err != nil || n < 8 || n > 10 {
		row.Reason = "unconfirmed"
		return row, 0, nil
	}
	if a != nil && n != a.Major {
		row.State = "na"
		row.Reason = "otherOS"
		return row, 0, nil
	}
	raw, err := store.GetAssetPackages(inv.ProjectID, inv.ID, key, h.PackageTask)
	var packages []assets.Package
	if err != nil || json.Unmarshal([]byte(raw), &packages) != nil || len(packages) != h.PackageCount {
		row.Reason = "noRPM"
		return row, 0, nil
	}
	return row, n, packages
}

func assessPackages(row Host, packages []assets.Package, fixes fixIndex) Host {
	below, uncertain, core, running, oldRunning, currentKernel := false, false, false, false, false, false
	repaired := map[string]bool{}
	for _, pkg := range packages {
		if pkg.Name == "" || pkg.Arch == "" || pkg.Version == "" {
			uncertain = true
			continue
		}
		fix, ok := fixes[pkg.Name+"/"+pkg.Arch]
		if !ok {
			continue
		}
		e := Evidence{Name: pkg.Name, Arch: pkg.Arch, Installed: pkg.Version, Fixed: fix.Version, State: "fixed"}
		cmp, valid := compare(pkg.Version, fix.Version)
		switch {
		case !valid || strings.Contains(pkg.Version, ".module") || strings.Contains(fix.Version, ".module"):
			e.State = "ambiguous"
			uncertain = true
		case pkg.Vendor != "Rocky Enterprise Software Foundation" && pkg.Vendor != "Rocky Linux":
			e.State = "vendor"
			uncertain = true
		case pkg.Name == "kernel-core":
			core = true
			_, v, r, _ := evr(pkg.Version)
			active := v+"-"+r+"."+pkg.Arch == row.Kernel
			running = running || active
			if cmp >= 0 {
				currentKernel = true
			} else if active {
				oldRunning = true
				e.State = "below"
			} else {
				e.State = "inactive"
			}
		case cmp < 0:
			e.State = "below"
			below = true
		}
		if e.State == "fixed" {
			repaired[e.Name+"/"+e.Arch] = true
		}
		row.Evidence = append(row.Evidence, e)
	}
	// Multiple kernel versions may be installed together. A new kernel on disk
	// does not establish the running kernel's patch level.
	if core && currentKernel {
		below = false
		for i, e := range row.Evidence {
			if e.State != "below" {
				continue
			}
			if (e.Name == "kernel" || strings.HasPrefix(e.Name, "kernel-modules")) && repaired[e.Name+"/"+e.Arch] {
				row.Evidence[i].State = "inactive"
			} else if e.Name != "kernel-core" {
				below = true
			}
		}
	}
	switch {
	case below || core && !currentKernel && !uncertain:
		row.State = "below"
		if core && !currentKernel {
			for i, e := range row.Evidence {
				if e.Name == "kernel-core" && e.State == "inactive" {
					row.Evidence[i].State = "below"
				}
			}
		}
	case uncertain:
		row.Reason = "ambiguous"
	case core && !running:
		row.Reason = "kernelUnknown"
	case oldRunning && currentKernel:
		row.State = "reboot"
	case len(row.Evidence) == 0:
		row.State = "na"
		row.Reason = "absent"
	default:
		row.State = "fixed"
	}
	return row
}

func Review(ctx context.Context, store db.Store, project int, a db.RockyAdvisory) (Report, error) {
	fixes := indexFixes(a)
	r, err := walkHosts(ctx, store, project, func(inv db.Inventory, key string, h *assets.Asset, now time.Time, index int) Host {
		return assess(store, inv, key, h, a, fixes, now)
	})
	slices.SortFunc(r.Rows, func(x, y Host) int { return strings.Compare(x.Hostname, y.Hostname) })
	return r, err
}

func walkHosts(ctx context.Context, store db.Store, project int, visit func(db.Inventory, string, *assets.Asset, time.Time, int) Host) (Report, error) {
	r := Report{At: time.Now().UTC(), Rows: []Host{}, Missing: []string{}}
	var params db.RetrieveQueryParams
	params.Ownership.WithoutOwnerOnly = true
	inventories, err := store.GetInventories(project, params, []db.InventoryType{db.InventoryBCC})
	if err != nil {
		return r, err
	}

	seen := map[string]int{}
	for _, inv := range inventories {
		cfg, err := bcc.Parse(inv.Inventory)
		if err != nil {
			r.Missing = append(r.Missing, inv.Name)
			continue
		}
		if cfg.Demo {
			continue
		}
		snapshot, err := assets.Read(store, inv)
		if err != nil {
			return r, err
		}
		r.Sources += len(cfg.Accounts)
		stale := snapshot.Synced == nil || snapshot.Synced.After(r.At) || r.At.Sub(*snapshot.Synced) > 24*time.Hour
		current := make(map[string]bool, len(cfg.Accounts))
		for _, acc := range cfg.Accounts {
			source := acc.Name + " / " + acc.Region
			current[source] = !stale && !slices.Contains(snapshot.Failed, source)
			if !current[source] {
				r.Missing = append(r.Missing, inv.Name+" / "+source)
			}
		}
		for key, h := range snapshot.Rows {
			if err = ctx.Err(); err != nil {
				return r, err
			}
			if i, ok := seen[key]; ok {
				r.Rows[i].State, r.Rows[i].Reason = "review", "duplicate"
				continue
			}
			row := visit(inv, key, h, r.At, len(r.Rows))
			if !current[h.Account+" / "+h.Region] {
				row.Evidence = []Evidence{}
				row.State, row.Reason = "review", "staleCloud"
			}
			seen[key] = len(r.Rows)
			r.Rows = append(r.Rows, row)
		}
	}
	return r, nil
}
