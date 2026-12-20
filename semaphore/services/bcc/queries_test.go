package bcc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/semaphoreui/semaphore/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testAccounts(n int) []Account {
	accounts := make([]Account, n)
	for i := range accounts {
		accounts[i] = Account{Name: fmt.Sprintf("demo-%02d", i+1), Region: "bj", KeyID: i + 1}
	}
	return accounts
}

func TestConcurrencySettings(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want int
	}{
		{"", 10}, {",\"concurrency\":1", 1}, {",\"concurrency\":20", 20},
		{",\"concurrency\":0", 0}, {",\"concurrency\":21", 0}, {",\"concurrency\":1.5", 0},
	} {
		cfg, err := Parse(`{"accounts":[{"name":"lab","region":"bj","key_id":1}]` + tc.raw + "}")
		if tc.want == 0 {
			require.Error(t, err)
			continue
		}
		require.NoError(t, err)
		assert.Equal(t, tc.want, cfg.Concurrency)
	}
}

func TestQueriesProgressAndRetry(t *testing.T) {
	cfg := Config{Concurrency: 10, Accounts: testAccounts(30)}
	var calls, active, peak atomic.Int32
	barrier := make(chan struct{})
	ready := make(chan struct{})
	var once sync.Once
	fetch := func(ctx context.Context, a Account) ([]Host, error) {
		count := calls.Add(1)
		n := active.Add(1)
		defer active.Add(-1)
		for p := peak.Load(); n > p && !peak.CompareAndSwap(p, n); p = peak.Load() {
		}
		if count == 10 {
			close(ready)
		}
		select {
		case <-ready:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		if count == 1 {
			return []Host{{Status: "partial"}}, errors.New("private cause")
		}
		select {
		case <-barrier:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		return []Host{{Target: Target{Account: a.Name}}}, nil
	}
	var failed int
	var seen []int
	err := query(t.Context(), cfg, fetch, nil, func(b SourceResult) error {
		once.Do(func() {
			assert.True(t, b.Failed)
			assert.Empty(t, b.Hosts)
			failed = b.Index
			close(barrier)
		})
		seen = append(seen, b.Index)
		return nil
	})
	require.NoError(t, err)
	assert.Len(t, seen, 30)
	assert.Equal(t, int32(10), peak.Load())
	require.NoError(t, query(t.Context(), cfg, fetch, &failed, func(b SourceResult) error {
		assert.False(t, b.Failed)
		assert.Equal(t, failed, b.Index)
		return nil
	}))
	assert.Equal(t, int32(31), calls.Load())
}

type keyRecorder struct {
	mu   sync.Mutex
	keys []int
}

func (s *keyRecorder) GetAccessKey(project, id int) (db.AccessKey, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keys = append(s.keys, id)
	// Stop immediately before any external call. Dispatch must fail closed.
	return db.AccessKey{}, errors.New("no test credentials")
}

func TestDispatchOnlyContactsSelectedSources(t *testing.T) {
	cfg := Config{Accounts: testAccounts(30)}
	raw, err := json.Marshal(cfg)
	require.NoError(t, err)
	inv := db.Inventory{ProjectID: 7, Inventory: string(raw)}
	targets := []Target{
		{Account: "demo-03", Region: "bj", Hostname: "web-1"},
		{Account: "demo-03", Region: "bj", Hostname: "web-2"},
		{Account: "demo-29", Region: "bj", Hostname: "web-3"},
	}
	recorder := &keyRecorder{}
	_, err = DiscoverSelected(t.Context(), inv, targets, recorder, nil)
	require.ErrorContains(t, err, "could not verify")
	assert.ElementsMatch(t, []int{3, 29}, recorder.keys)
	for _, other := range [][]Target{nil, append(targets, Target{Account: "demo-03", Region: "gz"}), {{Account: "demo-03", Region: "bj", Provider: "volcengine"}}} {
		_, err = DiscoverSelected(t.Context(), inv, other, recorder, nil)
		require.Error(t, err)
	}
	assert.Len(t, recorder.keys, 2)
	cfg.Accounts = append(cfg.Accounts, Account{Name: "demo-03", Region: "gz", KeyID: 3})
	sources, err := selectedSources(cfg, append(targets, Target{Account: "demo-03", Region: "gz"}))
	require.NoError(t, err)
	assert.Equal(t, []Account{cfg.Accounts[2], cfg.Accounts[28], cfg.Accounts[30]}, sources)
}

func TestQueryDisconnect(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	disconnected := errors.New("disconnected")
	err := query(ctx, Config{Accounts: testAccounts(30), Concurrency: 2}, func(ctx context.Context, a Account) ([]Host, error) {
		return nil, nil
	}, nil, func(b SourceResult) error { return disconnected })
	require.ErrorIs(t, err, disconnected)
}
