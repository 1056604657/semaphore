package bcc

import (
	"context"
	"errors"
	"github.com/semaphoreui/semaphore/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"io"
	"net/http"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestList(t *testing.T) {
	for _, loop := range []bool{false, true} {
		calls := 0
		client := &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
			calls++
			assert.Equal(t, "https://bcc.bj.baidubce.com/v2/instance", req.URL.Scheme+"://"+req.URL.Host+req.URL.Path)
			assert.Equal(t, "GET", req.Method)
			assert.NotEmpty(t, req.Header.Get("Authorization"))
			assert.NotContains(t, req.URL.String(), "dummy")
			raw := `{"isTruncated":true,"nextMarker":"second","instances":[{"id":"i-1","name":"display","hostname":"web-1","internalIp":"10.2.3.4","publicIp":"192.0.2.1","status":"Running"}]}`
			if calls == 2 {
				assert.Equal(t, "second", req.URL.Query().Get("marker"))
				if !loop {
					raw = `{"instances":[{"id":"i-2","hostname":"web-2","internalIp":"10.2.3.5","status":"Stopped"}]}`
				}
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(raw))}, nil
		})}
		hosts, err := list(t.Context(), client, Account{"lab", "bj", 1}, db.LoginPassword{Login: "dummy", Password: "test"})
		require.Equal(t, 2, calls)
		if loop {
			require.Error(t, err)
			require.Empty(t, hosts)
			continue
		}
		require.NoError(t, err)
		require.Len(t, hosts, 2)
		assert.Equal(t, "web-1", hosts[0].Hostname)
		assert.Equal(t, "10.2.3.4", hosts[0].IP)
		markUnavailable(hosts)
		assert.Empty(t, hosts[0].Blocked)
		assert.Equal(t, "inactive", hosts[1].Blocked)
	}
}

func TestPartialAndSelection(t *testing.T) {
	wanted := Target{ID: "i-123", Account: "one", Region: "bj", Hostname: "web-01", IP: "10.0.0.1"}
	result := collect(t.Context(), Config{Concurrency: 10, Accounts: []Account{{"one", "bj", 3}, {"two", "gz", 4}}}, func(ctx context.Context, a Account) ([]Host, error) {
		if a.KeyID == 4 {
			return nil, errors.New("private error")
		}
		return []Host{{Target: wanted, Status: "Running"}}, nil
	})
	assert.Equal(t, []string{"two / gz"}, result.Failed)
	require.Len(t, result.Hosts, 1)
	tpl := db.Template{App: db.AppAnsible, ProjectID: 1, InventoryID: new(3), TaskParams: db.MapStringAnyField{"allow_override_limit": true}}
	inv := db.Inventory{ID: 3, ProjectID: 1, Type: db.InventoryBCC, Inventory: `{"accounts":[{"name":"one","region":"bj","key_id":3}]}`}
	task := db.Task{Params: db.MapStringAnyField{"limit": []string{"web-01"}, "bcc_targets": []Target{wanted}}}
	selected, err := Selection(task, tpl, inv, nil)
	require.NoError(t, err)
	data, err := Inventory(selected, result)
	require.NoError(t, err)
	assert.Contains(t, data, "ansible_host: 10.0.0.1")
	assert.Contains(t, data, "ansible_user: ansible")
	assert.NotContains(t, data, "private error")
	wanted.Provider = "volcengine"
	task.Params["bcc_targets"] = []Target{wanted}
	_, err = Selection(task, tpl, inv, nil)
	require.ErrorContains(t, err, "only accepts BCC")
	wanted.Provider = "bcc"
	task.Params["bcc_targets"] = []Target{wanted}
	selected, err = Selection(task, tpl, inv, nil)
	require.NoError(t, err)
	_, err = Inventory(selected, result)
	require.NoError(t, err)
	selected[0].ID = "replaced"
	_, err = Inventory(selected, result)
	require.Error(t, err)
	task.Params["limit"] = []string{"all"}
	_, err = Selection(task, tpl, inv, nil)
	require.Error(t, err)
	_, err = Selection(db.Task{}, tpl, inv, nil)
	require.Error(t, err)
	inv.Inventory = `{"demo":true}`
	_, err = Selection(task, tpl, inv, nil)
	require.ErrorContains(t, err, "demo")
}

func TestPreviewClouds(t *testing.T) {
	live := Result{Total: 1, Hosts: []Host{{Status: "Running"}}}
	assert.Equal(t, live, live.WithPreviewClouds())
	original := demo()
	assert.Len(t, original.Hosts, 220)
	preview := original.WithPreviewClouds()
	require.True(t, preview.Demo)
	require.Len(t, preview.Hosts, 420)
	assert.Equal(t, 24, preview.Total)
	for _, h := range preview.Hosts[220:] {
		assert.Equal(t, "volcengine", h.Provider)
		assert.Empty(t, h.Blocked)
	}
	_, err := Inventory([]Target{preview.Hosts[220].Target}, preview)
	require.ErrorContains(t, err, "no live")
}

func TestInvalidAccountsAndHosts(t *testing.T) {
	for _, raw := range []string{`{}`, `{"accounts":[{"name":"one","region":"foo.example","key_id":1}]}`, `{"demo":true,"sk":"not-allowed"}`, `{"demo":true,"accounts":[{}]}`} {
		_, err := Parse(raw)
		require.Error(t, err)
	}
	hosts := []Host{}
	for _, name := range []string{"all", "localhost", "bad,host", "dup", "dup", "public"} {
		h := Host{Target: Target{ID: "id", Hostname: name, IP: "10.0.0.1"}, Status: "Running"}
		if name == "public" {
			h.IP = "192.0.2.1"
		}
		hosts = append(hosts, h)
	}
	markUnavailable(hosts)
	for _, h := range hosts {
		assert.NotEmpty(t, h.Blocked)
	}
}

type grantsStore struct {
	db.Store
	member db.ProjectMember
	grant  db.ProjectUserPermission
}

func (s grantsStore) GetUser(id int) (db.User, error) { return db.User{ID: id}, nil }
func (s grantsStore) GetProjectMember(projectID, userID int) (db.ProjectMember, error) {
	return s.member, nil
}
func (s grantsStore) GetTemplatePermission(projectID, templateID, userID int) (db.ProjectUserPermission, error) {
	return s.grant, nil
}

func TestDispatchAuthorization(t *testing.T) {
	store := grantsStore{member: db.ProjectMember{Roles: []db.Role{{Permissions: db.CanReadProject}}}, grant: db.CanRunProjectTasks}
	task := db.Task{UserID: new(1), ProjectID: 1, TemplateID: 3}
	assert.True(t, Authorized(store, task))
	store.grant = 0
	assert.False(t, Authorized(store, task))
	store.member.Roles[0].Permissions = db.CanRunProjectTasks
	assert.False(t, Authorized(store, task))
	task.UserID = nil
	assert.False(t, Authorized(store, task))
}
