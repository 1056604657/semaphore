package projects

import (
	"encoding/json"
	"testing"

	"github.com/semaphoreui/semaphore/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTargetHosts(t *testing.T) {
	raw := []byte(`{
  "account_test":{"hosts":["web"],"children":["nested"]},
  "nested":{"hosts":["web","db"],"children":["account_test"]},
  "account_other":{"hosts":["other"]},
  "vpc_blue":{"hosts":["db"]},
  "tag_app":{"hosts":["web","other"]},
  "_meta":{"hostvars":{"web":{"hostname":"app","ansible_host":"192.0.2.1","vpc_id":"blue","tags":{"env":"test"},"ansible_password":"private"}}}
 }`)
	var groups targetInventory
	require.NoError(t, json.Unmarshal(raw, &groups))
	got, err := groups.targetHosts("account_test")
	want := []targetHost{{ID: "db", VPC: "vpc_blue", Tags: []string{}}, {ID: "web", Name: "app", IP: "192.0.2.1", VPC: "blue", Tags: []string{"env=test", "tag_app"}}}
	require.NoError(t, err)
	assert.Equal(t, want, got)
	options := []db.SurveyVarEnumValue{{Value: "account_test"}, {Value: "account_other"}}
	assert.True(t, groups.containsSelection(options, []string{"web", "db"}))
	assert.False(t, groups.containsSelection(options, []string{"web", "other"}))
	for _, id := range []string{"all", "web,*", "nested", "account_test"} {
		t.Run(id, func(t *testing.T) {
			assert.False(t, groups.containsSelection(options, []string{id}))
			var bad targetInventory
			require.NoError(t, json.Unmarshal([]byte(`{"account_test":{"hosts":["`+id+`"]},"nested":{}}`), &bad))
			_, err := bad.targetHosts("account_test")
			assert.Error(t, err)
		})
	}
}
