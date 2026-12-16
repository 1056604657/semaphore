package server

import (
	"testing"

	"github.com/semaphoreui/semaphore/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBCCCredential(t *testing.T) {
	for _, raw := range []string{
		`{"demo":{"ak":"a","sk":"s","region":"gz"},"other":{"sk":"private"}}`,
		`[{"demo":{"ak":"a","sk":"s","region":"gz"}},{"other":{"sk":"private"}}]`,
	} {
		selected, err := bccCredential([]byte(raw), "demo")
		require.NoError(t, err)
		assert.JSONEq(t, `{"ak":"a","sk":"s","region":"gz"}`, string(selected))
	}
	for _, raw := range []string{`{"other":{}}`, `[{"demo":{}},{"demo":{}}]`, `["demo:{}"]`, `invalid`} {
		_, err := bccCredential([]byte(raw), "demo")
		assert.Error(t, err)
	}
}

func TestBCCSelection(t *testing.T) {
	options := []db.SurveyVarEnumValue{{Value: "account_demo"}}
	raw := []byte(`{"_meta":{"hostvars":{"demo__bj__i-1":{"ansible_host":"192.0.2.2","tags":{"role":"web"}},"demo__bj__i-2":{"ansible_host":"192.0.2.3"}}}}`)
	assert.Equal(t, "demo", BCCAccount(options, "demo__bj__i-1"))
	assert.Empty(t, BCCAccount(options, "other__bj__i-1"))
	out, err := BCCSelection(raw, "demo", "demo__bj__i-1")
	require.NoError(t, err)
	assert.JSONEq(t, `{"all":{"hosts":{"demo__bj__i-1":{"ansible_host":"192.0.2.2"}}}}`, out)
	for _, s := range []string{"", "all", "*", "demo__bj__i-1,other__bj__i-1", "demo__bj__i-3"} {
		_, err = BCCSelection(raw, "demo", s)
		assert.Error(t, err)
	}
}
