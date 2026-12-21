// Package bcc resolves a project's explicitly configured read-only BCC accounts.
package bcc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/baidubce/bce-sdk-go/auth"
	bhttp "github.com/baidubce/bce-sdk-go/http"
	"github.com/baidubce/bce-sdk-go/services/bcc/api"
	"github.com/semaphoreui/semaphore/db"
)

type Account struct {
	Name   string `json:"name"`
	Region string `json:"region"`
	KeyID  int    `json:"key_id"`
}
type Config struct {
	All         bool      `json:"all_accounts,omitempty"`
	SourceIDs   []string  `json:"source_ids,omitempty"`
	Demo        bool      `json:"demo"`
	Accounts    []Account `json:"accounts"`
	Concurrency int       `json:"concurrency,omitempty"`
}

func Parse(raw string) (Config, error) {
	cfg := Config{Concurrency: 10}
	invalid := errors.New("invalid BCC accounts: choose demo or 1–100 distinct account/region pairs with project credentials")
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&cfg) != nil || decoder.Decode(new(any)) != io.EOF || len(cfg.Accounts) > 100 || len(cfg.SourceIDs) > 100 {
		return Config{}, invalid
	}
	modes := 0
	for _, mode := range []bool{cfg.Demo, cfg.All, len(cfg.SourceIDs) > 0, len(cfg.Accounts) > 0} {
		if mode {
			modes++
		}
	}
	if modes != 1 {
		return Config{}, invalid
	}
	if cfg.Concurrency < 1 || cfg.Concurrency > 20 {
		return Config{}, errors.New("BCC concurrency must be between 1 and 20")
	}
	region := regexp.MustCompile("^[a-z][a-z0-9-]{0,19}$")
	names := map[string]bool{}
	keys := map[string]bool{}
	for _, a := range cfg.Accounts {
		name := a.Name + "/" + a.Region
		key := fmt.Sprintf("%d/%s", a.KeyID, a.Region)
		if a.KeyID < 1 || strings.TrimSpace(a.Name) == "" || len(a.Name) > 120 || !region.MatchString(a.Region) || names[name] || keys[key] {
			return Config{}, invalid
		}
		names[name], keys[key] = true, true
	}
	return cfg, nil
}

type Target struct {
	ID       string `json:"id"`
	Account  string `json:"account"`
	Region   string `json:"region"`
	Hostname string `json:"hostname"`
	IP       string `json:"ip"`
	Provider string `json:"provider,omitempty"` // Empty identifies legacy BCC targets.
}
type Host struct {
	CPU      int    `json:"cpu,omitempty"`
	MemoryGB int    `json:"memory_gb,omitempty"`
	Zone     string `json:"zone,omitempty"`
	Spec     string `json:"spec,omitempty"`
	Target
	Status  string   `json:"status"`
	Tags    []string `json:"tags,omitempty"`
	Blocked string   `json:"blocked,omitempty"`
}
type Result struct {
	VerifiedAccounts []Account `json:"-"`
	Hosts            []Host    `json:"hosts"`
	Failed           []string  `json:"failed"`
	Total            int       `json:"total"`
	Demo             bool      `json:"demo"`
}

type KeyStore interface {
	GetAccessKey(int, int) (db.AccessKey, error)
}
type Decryptor interface{ DeserializeSecret(*db.AccessKey) error }

func Credential(store KeyStore, project, id int) (db.AccessKey, error) {
	key, err := store.GetAccessKey(project, id)
	if err != nil || key.Owner != db.AccessKeyShared || key.Type != db.AccessKeyLoginPassword || key.SourceStorageType != nil || key.ProjectID == nil || *key.ProjectID != project {
		return db.AccessKey{}, errors.New("BCC requires a local login/password credential in this project")
	}
	return key, nil
}

type fetcher func(context.Context, Account) ([]Host, error)

func liveFetcher(projectID int, store KeyStore, decrypt Decryptor) fetcher {
	client := &http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return func(ctx context.Context, a Account) ([]Host, error) {
		key, err := Credential(store, projectID, a.KeyID)
		if err != nil || decrypt.DeserializeSecret(&key) != nil {
			return nil, errors.New("credential unavailable")
		}
		return list(ctx, client, a, key.LoginPassword)
	}
}

func Discover(ctx context.Context, inv db.Inventory, store KeyStore, decrypt Decryptor) (Result, error) {
	cfg, err := Resolve(store, inv)
	if err != nil {
		return Result{}, err
	}
	if cfg.Demo {
		return demo(), nil
	}
	return DiscoverConfig(ctx, cfg, inv.ProjectID, store, decrypt), nil
}

func DiscoverConfig(ctx context.Context, cfg Config, project int, store KeyStore, decrypt Decryptor) Result {
	return collect(ctx, cfg, liveFetcher(project, store, decrypt))
}

// DiscoverSelected is the dispatch path. Never fall back to all sources or accept
// credentials, endpoints or unconfigured account/region pairs from task parameters.
func DiscoverSelected(ctx context.Context, inv db.Inventory, targets []Target, store KeyStore, decrypt Decryptor) (Result, error) {
	cfg, err := Resolve(store, inv)
	if err != nil {
		return Result{}, err
	}
	sources, err := selectedSources(cfg, targets)
	if err != nil {
		return Result{}, err
	}
	cfg.Accounts = sources
	result := collect(ctx, cfg, liveFetcher(inv.ProjectID, store, decrypt))
	result.VerifiedAccounts = sources
	if len(result.Failed) > 0 {
		return Result{}, errors.New("could not verify selected BCC accounts")
	}
	return result, nil
}

func selectedSources(cfg Config, targets []Target) ([]Account, error) {
	type source struct{ name, region string }
	wanted := make(map[source]bool)
	invalid := errors.New("select targets from configured BCC accounts and regions")
	if cfg.Demo || len(targets) == 0 {
		return nil, invalid
	}
	for _, t := range targets {
		if t.Provider != "" && t.Provider != "bcc" {
			return nil, invalid
		}
		wanted[source{t.Account, t.Region}] = true
	}
	var sources []Account
	for _, a := range cfg.Accounts {
		k := source{a.Name, a.Region}
		if wanted[k] {
			sources = append(sources, a)
			delete(wanted, k)
		}
	}
	if len(wanted) > 0 {
		return nil, invalid
	}
	return sources, nil
}

// Use the SDK signer and response model with cancellable HTTPS requests.
// The browser cannot supply endpoints, credentials or continuation tokens.
func list(ctx context.Context, client *http.Client, a Account, secret db.LoginPassword) ([]Host, error) {
	cred, err := auth.NewBceCredentials(secret.Login, secret.Password)
	if err != nil {
		return nil, err
	}
	var hosts []Host
	marker := ""
	seen := map[string]bool{}
	for page := 0; page < 100; page++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://bcc."+a.Region+".baidubce.com/v2/instance", nil)
		if err != nil {
			return nil, err
		}
		q := req.URL.Query()
		q.Set("maxKeys", "100")
		if marker != "" {
			q.Set("marker", marker)
		}
		req.URL.RawQuery = q.Encode()
		signed := &bhttp.Request{}
		signed.SetUri(req.URL.Path)
		signed.SetMethod(req.Method)
		signed.SetHeader(bhttp.HOST, req.URL.Host)
		for k := range q {
			signed.SetParam(k, q.Get(k))
		}
		(&auth.BceV1Signer{}).Sign(signed, cred, &auth.SignOptions{HeadersToSign: auth.DEFAULT_HEADERS_TO_SIGN, ExpireSeconds: 300})
		req.Header.Set("Authorization", signed.Header(bhttp.AUTHORIZATION))
		res, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		var data api.ListInstanceResult
		err = json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(&data)
		res.Body.Close()
		if res.StatusCode != http.StatusOK || err != nil || data.Instances == nil {
			return nil, errors.New("BCC list unavailable")
		}
		for _, i := range data.Instances {
			h := Host{Target: Target{ID: i.InstanceId, Account: a.Name, Region: a.Region, Hostname: i.Hostname, IP: i.InternalIP}, Status: string(i.Status), CPU: i.CpuCount, MemoryGB: i.MemoryCapacityInGB, Zone: i.ZoneName, Spec: i.Spec}
			for _, tag := range i.Tags {
				h.Tags = append(h.Tags, tag.TagKey+"="+tag.TagValue)
			}
			hosts = append(hosts, h)
		}
		if !data.IsTruncated {
			return hosts, nil
		}
		marker = data.NextMarker
		if marker == "" || seen[marker] {
			break
		}
		seen[marker] = true
	}
	return nil, errors.New("incomplete BCC pagination")
}

// SourceResult is emitted only once a source has loaded all of its pages.
// A failed request never publishes its partial hosts or provider error.
type SourceResult struct {
	Index   int    `json:"index"`
	Account string `json:"account"`
	Region  string `json:"region"`
	Hosts   []Host `json:"hosts"`
	Failed  bool   `json:"failed"`
}

// Stream runs a live query or retries exactly one validated source.
func Stream(ctx context.Context, cfg Config, projectID int, store KeyStore, decrypt Decryptor, retry *int, emit func(SourceResult) error) error {
	if cfg.Demo || (retry != nil && (*retry < 0 || *retry >= len(cfg.Accounts))) {
		return errors.New("invalid live BCC source")
	}
	return query(ctx, cfg, liveFetcher(projectID, store, decrypt), retry, func(b SourceResult) error {
		markUnavailable(b.Hosts)
		return emit(b)
	})
}

// Only the caller goroutine writes to the response. Cancellation also stops
// requests that are queued for a slot, including when the client disconnects.
func query(parent context.Context, cfg Config, fetch fetcher, retry *int, emit func(SourceResult) error) error {
	ctx, cancel := context.WithTimeout(parent, 25*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	slots := make(chan struct{}, cfg.Concurrency)
	ready := make(chan SourceResult, len(cfg.Accounts))
	for i, a := range cfg.Accounts {
		if retry != nil && i != *retry {
			continue
		}
		wg.Go(func() {
			b := SourceResult{Index: i, Account: a.Name, Region: a.Region, Failed: true}
			defer func() { ready <- b }()
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			case <-ctx.Done():
				return
			}
			if ctx.Err() != nil {
				return
			}
			timeout, stop := context.WithTimeout(ctx, 8*time.Second)
			defer stop()
			if hosts, err := fetch(timeout, a); err == nil && timeout.Err() == nil {
				b.Hosts = hosts
				b.Failed = false
			}
		})
	}
	go func() { wg.Wait(); close(ready) }()
	for b := range ready {
		if err := parent.Err(); err != nil {
			return err
		}
		if err := emit(b); err != nil {
			return err
		}
	}
	return nil
}

func collect(ctx context.Context, cfg Config, fetch fetcher) Result {
	batches := make([]SourceResult, len(cfg.Accounts))
	_ = query(ctx, cfg, fetch, nil, func(b SourceResult) error {
		batches[b.Index] = b
		return nil
	})
	result := Result{Hosts: []Host{}, Failed: []string{}, Total: len(cfg.Accounts)}
	for i, b := range batches {
		a := cfg.Accounts[i]
		if b.Failed || b.Account == "" {
			result.Failed = append(result.Failed, a.Name+" / "+a.Region)
			continue
		}
		result.Hosts = append(result.Hosts, b.Hosts...)
	}
	markUnavailable(result.Hosts)
	return result
}

func markUnavailable(hosts []Host) {
	names, ips := map[string]int{}, map[string]int{}
	for _, h := range hosts {
		names[strings.ToLower(h.Hostname)]++
		ips[h.IP]++
	}
	valid := regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,252}$")
	for i, h := range hosts {
		name := strings.ToLower(h.Hostname)
		ip, _ := netip.ParseAddr(h.IP)
		switch {
		case h.Status != "Running":
			hosts[i].Blocked = "inactive"
		case h.ID == "" || !valid.MatchString(name) || name == "all" || name == "managed" || name == "ungrouped" || name == "localhost" || !ip.Is4() || !ip.IsPrivate():
			hosts[i].Blocked = "invalid"
		case names[name] > 1 || ips[h.IP] > 1 || names[h.IP] > 0 || ips[name] > 0:
			hosts[i].Blocked = "duplicate"
		}
	}
}

func demo() Result {
	r := Result{Demo: true, Total: 22, Failed: []string{}}
	for n := 1; n <= 22; n++ {
		for i := 1; i <= 10; i++ {
			region := []string{"bj", "gz", "su"}[(n-1)%3]
			role := []string{"web", "api", "worker", "cache", "db"}[(i-1)%5]
			h := Host{Target: Target{ID: fmt.Sprintf("demo-%d-%d", n, i), Account: fmt.Sprintf("Sandbox %02d", n), Region: region, Hostname: fmt.Sprintf("%s-%s-%02d-%02d", region, role, n, i), IP: fmt.Sprintf("10.80.%d.%d", n, 10+i)}, Status: "Running", Tags: []string{"role=" + role}}
			if i == 7 {
				h.Status = "Stopped"
			}
			r.Hosts = append(r.Hosts, h)
		}
	}
	markUnavailable(r.Hosts)
	return r
}

// WithPreviewClouds adds two synthetic ECS accounts only to demo inventories.
// The regular BCC discovery API and dispatch path never request this extension.
func (r Result) WithPreviewClouds() Result {
	if !r.Demo {
		return r
	}
	for n, region := range []string{"cn-beijing", "cn-shanghai"} {
		r.Total++
		for i := 1; i <= 100; i++ {
			h := Host{Target: Target{
				Provider: "volcengine",
				ID:       fmt.Sprintf("preview-ecs-%d-%d", n+1, i),
				Account:  fmt.Sprintf("Lab %02d", n+1),
				Region:   region,
				Hostname: fmt.Sprintf("ecs-%02d-%03d", n+1, i),
				IP:       fmt.Sprintf("10.90.%d.%d", n+1, i+10),
			}, Status: "Running"}
			r.Hosts = append(r.Hosts, h)
		}
	}
	markUnavailable(r.Hosts)
	return r
}
