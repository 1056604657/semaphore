// Package rocky compares vendor errata with previously collected RPM inventory.
package rocky

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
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
	if json.Unmarshal(raw, &batch) != nil || batch.Page != page || batch.Total <= 0 || len(batch.Advisories) == 0 || len(batch.Advisories) != min(100, batch.Total-page*100) {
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
	return rows, batch.Total, nil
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
		return nil, 0, statusError(resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, 0, err
	}
	return parsePage(raw, page)
}

type statusError int

func (s statusError) Error() string { return fmt.Sprintf("Rocky HTTP %d", s) }

func failure(err error) (string, int) {
	var status statusError
	var cert *tls.CertificateVerificationError
	var dns *net.DNSError
	var network net.Error
	switch {
	case errors.As(err, &status):
		return "http", int(status)
	case errors.As(err, &cert):
		return "tls", 0
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout", 0
	case errors.As(err, &dns):
		return "dns", 0
	case errors.As(err, &network):
		if network.Timeout() {
			return "timeout", 0
		}
		return "network", 0
	default:
		return "format", 0
	}
}

// RequestSync persists the job before returning. The server worker, not the
// browser request, owns the download. A failed run keeps its next unread page.
func RequestSync(store db.RockyStore) error {
	for range 3 {
		f, err := store.GetRockyFeed()
		if err != nil || f.Running {
			return err
		}
		if f.Total == 0 || f.Next >= f.Pages {
			f.Next = 0
		}
		f.Running = true
		f.Failed = false
		f.Failures, f.RetryAt, f.Error, f.HTTPStatus = 0, 0, "", 0
		err = store.SaveRockyFeed(f, nil)
		if !errors.Is(err, db.ErrInvalidOperation) {
			return err
		}
	}
	return db.ErrInvalidOperation
}

type pageReader func(context.Context, int) ([]db.RockyAdvisory, int, error)

// One lease and one atomic commit per page. Multiple application instances
// can resume after a worker exits, without overwriting a newer cursor.
func refresh(ctx context.Context, store db.RockyStore, auto bool, now time.Time, read pageReader) error {
	f, err := store.GetRockyFeed()
	if err != nil || f.LeaseUntil > now.UnixMilli() || f.RetryAt > now.UnixMilli() {
		return err
	}
	age := func(ms int64) time.Duration { return now.Sub(time.UnixMilli(ms)) }
	headOnly := false
	if !f.Running {
		if !auto || f.Failed && age(f.Attempt) < 15*time.Minute {
			return nil
		}
		if f.Next >= f.Pages && f.Total > 0 && age(f.Completed) < 7*24*time.Hour {
			if age(f.Updated) < 6*time.Hour {
				return nil
			}
			headOnly = true
		} else if f.Next >= f.Pages || f.Total == 0 {
			f.Next = 0
		}
		f.Failures = 0
		f.Running = true
	}
	page := f.Next
	if headOnly {
		page = 0
	}
	f.LeaseUntil = now.Add(90 * time.Second).UnixMilli()
	f.Attempt = now.UnixMilli()
	if err = store.SaveRockyFeed(f, nil); err != nil {
		return err
	}
	f.Revision++
	rows, total, err := read(ctx, page)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	f.LeaseUntil = 0
	f.Failed = err != nil
	if err != nil {
		f.Error, f.HTTPStatus = failure(err)
		f.Failures++
		f.Running = f.Failures < 3 && !headOnly
		f.RetryAt = 0
		if f.Running {
			f.RetryAt = now.Add(time.Duration(f.Failures) * 30 * time.Second).UnixMilli()
		}
		if e := store.SaveRockyFeed(f, nil); e != nil {
			return e
		}
		return err
	}
	f.Failures, f.RetryAt, f.Error, f.HTTPStatus = 0, 0, "", 0
	if page == 0 {
		f.Updated = f.Attempt
	}
	f.Total = total
	f.Pages = (total + 99) / 100
	if !headOnly {
		f.Next = page + 1
	}
	f.Next = min(f.Next, f.Pages)
	f.Running = f.Next < f.Pages
	if !f.Running && !headOnly {
		f.Completed = f.Attempt
	}
	if err = store.SaveRockyFeed(f, rows); err != nil && !errors.Is(err, db.ErrInvalidOperation) {
		// Rollback left the leased revision intact. Keep the old cursor on write failure.
		old, e := store.GetRockyFeed()
		if e == nil && old.Revision == f.Revision {
			old.LeaseUntil, old.Running, old.Failed, old.Error = 0, false, true, "storage"
			if e = store.SaveRockyFeed(old, nil); e != nil {
				return e
			}
		}
	}
	return err
}

// The environment flag controls scheduled updates only. No project data is
// read by this worker and only explicitly queued jobs run when auto is off.
func Run(ctx context.Context, store db.RockyStore, auto bool) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		if err := refresh(ctx, store, auto, time.Now(), fetch); err != nil && ctx.Err() == nil && !errors.Is(err, db.ErrInvalidOperation) {
			log.WithError(err).Warn("Rocky sync failed, keeping cached advisories")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
