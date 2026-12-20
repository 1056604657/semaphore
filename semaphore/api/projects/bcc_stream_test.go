package projects

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/semaphoreui/semaphore/services/bcc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStreamTargets(t *testing.T) {
	cfg := bcc.Config{Accounts: make([]bcc.Account, 30)}
	for _, args := range []string{"retry=-1&revision=test", "retry=30&revision=test", "retry=abc", "retry=2&revision=changed", "retry=0"} {
		rec := httptest.NewRecorder()
		streamTargets(rec, httptest.NewRequest(http.MethodPost, "/?"+args, nil), cfg, "test", nil)
		assert.Equal(t, http.StatusConflict, rec.Code)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/?retry=2&revision=test", nil)
	streamTargets(rec, req, cfg, "test", func(index *int, emit func(bcc.SourceResult) error) error {
		require.NotNil(t, index)
		assert.Equal(t, 2, *index)
		assert.True(t, rec.Flushed)
		assert.JSONEq(t, `{"total":30,"revision":"test"}`, rec.Body.String())
		require.NoError(t, emit(bcc.SourceResult{Index: *index, Account: "example", Region: "bj", Failed: true}))
		assert.Contains(t, rec.Body.String(), `"failed":true`)
		assert.NotContains(t, rec.Body.String(), "done")
		return nil
	})
	assert.Equal(t, "application/x-ndjson", rec.Header().Get("Content-Type"))
	assert.Equal(t, "no", rec.Header().Get("X-Accel-Buffering"))
	lines := strings.Split(strings.TrimSpace(rec.Body.String()), "\n")
	require.Len(t, lines, 3)
	assert.JSONEq(t, `{"done":true}`, lines[2])
}
