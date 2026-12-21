package rocky

import (
	"context"
	"encoding/json"
	"slices"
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
	if len(result.Rows) == 0 || len(result.Missing) > 0 || time.Since(time.UnixMilli(feed.Updated)) > 24*time.Hour || slices.ContainsFunc(result.Rows, func(h Host) bool { return h.Reason != "" }) {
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
	for id := range after {
		if !before[id] {
			r.Added = append(r.Added, id)
		}
	}
	type identity struct{ account, region, id string }
	key := func(h Host) identity { return identity{h.Account, h.Region, h.ID} }
	current := map[identity]int{}
	for i, h := range r.Rows {
		if _, ok := current[key(h)]; ok || h.Reason != "" {
			current[key(h)] = -1
		} else {
			current[key(h)] = i
		}
	}
	uncertain := map[string]bool{}
	for _, g := range prev.Groups {
		if !slices.ContainsFunc(g.CVEs, func(c string) bool { return !after[c] }) {
			continue
		}
		for _, p := range g.Patches {
			k := p.Name + "/" + p.Arch
			byHost := map[int][]assets.Package{}
			for _, e := range index[g.Major][k] {
				byHost[e.host] = append(byHost[e.host], e.pkg)
			}
			fixes := fixIndex{k: {Name: p.Name, Arch: p.Arch, Version: p.Fixed}}
			for _, old := range p.Hosts {
				if old < 0 || old >= len(prev.Rows) {
					for _, c := range g.CVEs {
						uncertain[c] = true
					}
					break
				}
				i, ok := current[key(prev.Rows[old])]
				if !ok || i < 0 || r.Rows[i].At == nil || !r.Rows[i].At.After(prev.At) || assessPackages(Host{Kernel: r.Rows[i].Kernel}, byHost[i], fixes).State != "fixed" {
					for _, c := range g.CVEs {
						uncertain[c] = true
					}
					break
				}
			}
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
