package rocky

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/services/assets"
)

func Saved(store db.RockyStore, project int) (*ImpactReport, error) {
	raw, err := store.GetRockyReport(project)
	if err != nil || raw == "" {
		return nil, err
	}
	var r ImpactReport
	if err = json.Unmarshal([]byte(raw), &r); err != nil {
		return nil, err
	}
	return &r, nil
}

func (s Scheduler) publish(ctx context.Context, project int) (string, *string) {
	feed, err := s.Store.GetRockyFeed()
	if err != nil || feed.Running || feed.Failed || feed.Completed == 0 || feed.Next < feed.Pages || feed.Total == 0 {
		return "feedUnavailable", nil
	}
	previous, err := Saved(s.Store, project)
	if err != nil {
		return "failed", nil
	}
	result, err := impact(ctx, s.Store, project, previous)
	if err != nil {
		return "failed", nil
	}
	latest, err := s.Store.GetRockyFeed()
	if err != nil || feed.Revision != latest.Revision {
		return "feedUnavailable", nil
	}
	result.FeedTime = feed.Updated
	raw, err := json.Marshal(result)
	if err != nil {
		return "failed", nil
	}
	text := string(raw)
	if len(result.Rows) == 0 || len(result.Missing) > 0 || result.Skipped > 0 || len(result.Pending) > 0 || time.Since(time.UnixMilli(feed.Updated)) > 24*time.Hour || slices.ContainsFunc(result.Rows, func(h Host) bool { return h.Reason != "" || h.State == "review" }) {
		return "partial", &text
	}
	return "success", &text
}

func ids(r *ImpactReport) map[string]bool {
	m := map[string]bool{}
	for _, g := range r.Groups {
		for _, id := range g.CVEs {
			m[id] = true
		}
	}
	return m
}

// A disappeared match is only resolved with positive evidence for every
// previously affected package on the same instance. A missing host, removed
// package or an unverified vendor must never count as a successful update.
func (r *ImpactReport) changes(prev *ImpactReport, index map[int]map[string][]installed) {
	if prev == nil {
		return
	}
	r.Compared = &prev.At
	before, after := ids(prev), ids(r)
	for _, p := range prev.Pending {
		for _, c := range p.CVEs {
			before[c] = true
		}
	}
	for id := range after {
		if !before[id] {
			r.Added = append(r.Added, id)
		}
	}
	// Old reports lack a stable key. Never map a legacy label onto a new credential.
	key := func(h Host) string {
		if h.AssetKey != "" {
			return h.AssetKey
		}
		return "legacy:" + h.Account + "\x00" + h.Region + "\x00" + h.ID
	}
	current := map[string]int{}
	for i, h := range r.Rows {
		id := key(h)
		if _, ok := current[id]; ok || h.Reason != "" {
			current[id] = -1
		} else {
			current[id] = i
		}
	}
	type baseline struct {
		major                   int
		name, arch, fixed, cves string
	}
	active := map[baseline]map[int]bool{}
	for _, g := range r.Groups {
		cves := strings.Join(g.CVEs, ",")
		for _, p := range g.Patches {
			b := baseline{g.Major, p.Name, p.Arch, p.Fixed, cves}
			if active[b] == nil {
				active[b] = map[int]bool{}
			}
			for _, i := range p.Hosts {
				active[b][i] = true
			}
		}
	}
	uncertain := map[string]bool{}
	check := func(p pendingPatch) {
		k := p.Name + "/" + p.Arch
		b := baseline{p.Major, p.Name, p.Arch, p.Fixed, strings.Join(p.CVEs, ",")}
		var byHost map[int][]assets.Package
		fixes := fixIndex{k: {Name: p.Name, Arch: p.Arch, Version: p.Fixed}}
		var remaining []string
		for _, id := range p.Keys {
			i, ok := current[id]
			if ok && i >= 0 {
				if active[b][i] {
					continue
				}
				if byHost == nil {
					byHost = map[int][]assets.Package{}
					for _, e := range index[p.Major][k] {
						byHost[e.host] = append(byHost[e.host], e.pkg)
					}
				}
				h := r.Rows[i]
				if h.At != nil && h.At.After(p.Since) && assessPackages(Host{Kernel: h.Kernel}, byHost[i], fixes).State == "fixed" {
					continue
				}
			}
			for _, c := range p.CVEs {
				uncertain[c] = true
			}
			if !strings.HasPrefix(id, "legacy:") {
				remaining = append(remaining, id)
			}
		}
		if len(remaining) > 0 {
			p.Keys = remaining
			r.Pending = append(r.Pending, p)
		}
	}
	for _, p := range prev.Pending {
		check(p)
	}
	for _, g := range prev.Groups {
		for _, p := range g.Patches {
			item := pendingPatch{Major: g.Major, Name: p.Name, Arch: p.Arch, Fixed: p.Fixed, CVEs: g.CVEs, Since: prev.At}
			for _, old := range p.Hosts {
				if old < 0 || old >= len(prev.Rows) {
					for _, c := range g.CVEs {
						uncertain[c] = true
					}
					continue
				}
				item.Keys = append(item.Keys, key(prev.Rows[old]))
			}
			check(item)
		}
	}
	for id := range before {
		if after[id] {
			continue
		}
		if uncertain[id] {
			r.Unknown = append(r.Unknown, id)
		} else {
			r.Resolved = append(r.Resolved, id)
		}
	}
	slices.Sort(r.Added)
	slices.Sort(r.Resolved)
	slices.Sort(r.Unknown)
}
