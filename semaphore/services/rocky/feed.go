// Package rocky compares vendor errata with previously collected RPM inventory.
package rocky

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/semaphoreui/semaphore/db"
	log "github.com/sirupsen/logrus"
)

type upstreamPage struct {
	Page       int
	Total      int
	Advisories []struct {
		Name, Type, Severity, Synopsis, PublishedAt, RockyPublishedAt string
		RebootSuggested, RestartSuggested                             bool
		AffectedProducts                                              []string
		CVEs                                                          []struct{ Name string }
		RPMs                                                          map[string]struct{ NVRAs []string }
	}
}

func parsePage(raw []byte, page int) ([]db.RockyAdvisory, int, error) {
	var batch upstreamPage
	if json.Unmarshal(raw, &batch) != nil || batch.Page != page || batch.Total <= 0 || len(batch.Advisories) == 0 || len(batch.Advisories) > 100 {
		return nil, 0, errors.New("invalid Rocky feed page")
	}
	id := regexp.MustCompile(`^RLSA-[0-9]{4}:[0-9]+$`)
	cve := regexp.MustCompile(`^CVE-[0-9]{4}-[0-9]+$`)
	var rows []db.RockyAdvisory
	for _, r := range batch.Advisories {
		if r.Type != "TYPE_SECURITY" || !id.MatchString(r.Name) {
			continue
		}
		published, err := time.Parse(time.RFC3339, r.RockyPublishedAt)
		if err != nil {
			published, err = time.Parse(time.RFC3339, r.PublishedAt)
		}
		if err != nil {
			return nil, 0, err
		}
		for _, product := range r.AffectedProducts {
			major, err := strconv.Atoi(strings.TrimPrefix(product, "Rocky Linux "))
			if err != nil || !strings.HasPrefix(product, "Rocky Linux ") || major < 8 || major > 10 {
				continue
			}
			a := db.RockyAdvisory{ID: r.Name, Title: r.Synopsis, Published: published.UnixMilli(), Major: major,
				Severity: strings.ToLower(strings.TrimPrefix(r.Severity, "SEVERITY_")),
				Reboot:   r.RebootSuggested, Restart: r.RestartSuggested, CVEs: []string{}}
			for _, v := range r.CVEs {
				if cve.MatchString(v.Name) {
					a.CVEs = append(a.CVEs, v.Name)
				}
			}
			slices.Sort(a.CVEs)
			a.CVEs = slices.Compact(a.CVEs)
			names := r.RPMs[product].NVRAs
			slices.Sort(names)
			for _, name := range slices.Compact(names) {
				pkg, ok := parseRPM(name)
				if !ok {
					a.Incomplete = true
					continue
				}
				if pkg.Arch != "src" && pkg.Arch != "nosrc" {
					a.Fixes = append(a.Fixes, pkg)
				}
			}
			a.Count = len(a.Fixes)
			a.Incomplete = a.Incomplete || a.Count == 0
			payload, _ := json.Marshal(a)
			a.Digest = fmt.Sprintf("%x", sha256.Sum256(payload))
			rows = append(rows, a)
		}
	}
	return rows, (batch.Total + 99) / 100, nil
}

func fetch(ctx context.Context, page int) ([]db.RockyAdvisory, int, error) {
	url := "https://errata.rockylinux.org/api/v2/advisories?limit=100"
	if page > 0 {
		url += "&page=" + strconv.Itoa(page)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, err
	}
	client := http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, 0, errors.New("Rocky feed unavailable")
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, 0, err
	}
	return parsePage(raw, page)
}

func Sync(ctx context.Context, store db.RockyStore, manual bool) error {
	return refresh(ctx, store, manual, time.Now(), fetch)
}

func refresh(ctx context.Context, store db.RockyStore, manual bool, now time.Time, read func(context.Context, int) ([]db.RockyAdvisory, int, error)) error {
	feed, err := store.GetRockyFeed()
	if err != nil {
		return err
	}
	since := func(ms int64) time.Duration { return now.Sub(time.UnixMilli(ms)) }
	if !manual && (since(feed.Attempt) < time.Minute || feed.Failed && since(feed.Attempt) < 15*time.Minute) {
		return nil
	}
	page := 0
	if !manual && since(feed.Updated) < 6*time.Hour {
		if feed.Next >= feed.Pages {
			if since(feed.Completed) < 7*24*time.Hour {
				return nil
			}
			feed.Next = 0
			if feed.Pages > 1 {
				feed.Next = 1
			}
		}
		page = feed.Next
	}
	items, pages, err := read(ctx, page)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	feed.Attempt = now.UnixMilli()
	feed.Failed = err != nil
	if err == nil {
		if page == 0 {
			feed.Updated = feed.Attempt
		}
		feed.Pages = pages
		feed.Next = max(feed.Next, page+1)
		if feed.Next >= pages && (page > 0 || feed.Completed == 0 || pages == 1) {
			feed.Completed = feed.Attempt
		}
	}
	if e := store.SaveRockyFeed(feed, items); e != nil {
		return e
	}
	return err
}

// Only the public feed is polled. No inventory, credentials or tasks are involved.
func Run(ctx context.Context, store db.RockyStore) {
	ticker := time.NewTicker(2 * time.Minute)
	defer ticker.Stop()
	for {
		if err := Sync(ctx, store, false); err != nil && ctx.Err() == nil {
			log.Warn("Rocky errata refresh unavailable, keeping cached advisories")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
