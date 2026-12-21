package rocky

import (
	"context"
	"time"

	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/services/assets"
)

// Share evidence across hosts and CVEs. Hosts are indices into Report.Rows.
type Patch struct {
	Evidence
	Hosts []int `json:"hosts"`
}
type ImpactGroup struct {
	ID        string   `json:"id"`
	Major     int      `json:"major"`
	Severity  string   `json:"severity"`
	Published int64    `json:"published"`
	CVEs      []string `json:"cves"`
	Patches   []Patch  `json:"patches"`
}

// Retain only the prior thresholds for hosts that have lost coverage.
// Do not put these entries in the current list of hosts to patch.
type pendingPatch struct {
	Major int       `json:"major"`
	Name  string    `json:"name"`
	Arch  string    `json:"arch"`
	Fixed string    `json:"fixed"`
	CVEs  []string  `json:"cves"`
	Keys  []string  `json:"keys"`
	Since time.Time `json:"since"`
}

type ImpactReport struct {
	Pending  []pendingPatch `json:"pending,omitempty"`
	Compared *time.Time     `json:"compared,omitempty"`
	Added    []string       `json:"added,omitempty"`
	Resolved []string       `json:"resolved,omitempty"`
	Unknown  []string       `json:"unknown,omitempty"`
	FeedTime int64          `json:"feed_time,omitempty"`
	Report
	Groups  []ImpactGroup `json:"groups"`
	Skipped int           `json:"skipped"`
}

type installed struct {
	host int
	pkg  assets.Package
}

// Impact joins the project's stored snapshots to the vendor catalog locally.
// Read each package list once, then visit only relevant hosts per advisory.
func Impact(ctx context.Context, store db.Store, project int) (ImpactReport, error) {
	return impact(ctx, store, project, nil)
}
func impact(ctx context.Context, store db.Store, project int, previous *ImpactReport) (ImpactReport, error) {
	result := ImpactReport{Groups: []ImpactGroup{}}
	index := map[int]map[string][]installed{}
	report, err := walkHosts(ctx, store, project, func(inv db.Inventory, key string, h *assets.Asset, now time.Time, i int) Host {
		row, major, packages := loadHost(store, inv, key, h, nil, now)
		if row.Reason != "" {
			return row
		}
		row.State = "checked"
		if index[major] == nil {
			index[major] = map[string][]installed{}
		}
		for _, pkg := range packages {
			k := pkg.Name + "/" + pkg.Arch
			index[major][k] = append(index[major][k], installed{i, pkg})
		}
		return row
	})
	if err != nil {
		return result, err
	}
	result.Report = report
	if len(index) == 0 {
		result.changes(previous, index)
		return result, nil
	}
	err = store.WalkRockyAdvisories(ctx, func(a db.RockyAdvisory) error {
		byPackage := index[a.Major]
		if len(byPackage) == 0 {
			return nil
		}
		if a.Incomplete || len(a.Fixes) == 0 || len(a.CVEs) == 0 {
			result.Skipped++
			return nil
		}
		matched := map[int][]assets.Package{}
		fixes := indexFixes(a)
		for key := range fixes {
			for _, entry := range byPackage[key] {
				if report.Rows[entry.host].Reason == "" {
					matched[entry.host] = append(matched[entry.host], entry.pkg)
				}
			}
		}
		group := ImpactGroup{ID: a.ID, Major: a.Major, Severity: a.Severity, Published: a.Published, CVEs: a.CVEs}
		positions := map[Evidence]int{}
		for i, pkgs := range matched {
			row := assessPackages(Host{Kernel: report.Rows[i].Kernel, State: "review"}, pkgs, fixes)
			if row.State == "reboot" && report.Rows[i].State != "review" {
				report.Rows[i].State = "reboot"
			}
			if row.State == "review" {
				report.Rows[i].State = "review"
			}
			for _, e := range row.Evidence {
				if e.State == "reboot" && report.Rows[i].State != "review" {
					report.Rows[i].State = "reboot"
				}
				if e.State == "vendor" || e.State == "ambiguous" {
					report.Rows[i].State = "review"
				}
				if row.State != "below" || e.State != "below" {
					continue
				}
				pos, ok := positions[e]
				if !ok {
					pos = len(group.Patches)
					positions[e] = pos
					group.Patches = append(group.Patches, Patch{Evidence: e})
				}
				patch := &group.Patches[pos]
				patch.Hosts = append(patch.Hosts, i)
			}
		}
		if len(group.Patches) > 0 {
			result.Groups = append(result.Groups, group)
		}
		return ctx.Err()
	})
	if err == nil {
		result.changes(previous, index)
	}
	return result, err
}
