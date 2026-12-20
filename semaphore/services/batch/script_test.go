package batch

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/services/bcc"
	"github.com/semaphoreui/semaphore/util"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func sample() Request {
	return Request{Name: "Check disks", Body: "printf '%s' '{{ 7*7 }}'", Concurrency: 10, Timeout: 300, Confirmed: true,
		Targets: []bcc.Target{{ID: "i-1", Hostname: "test", IP: "10.0.0.1", Account: "sandbox", Region: "bj"}}}
}

func TestRequest(t *testing.T) {
	req := sample()
	task, err := req.Task(Grant{Project: 1, Template: 2}, 42)
	require.NoError(t, err)
	data, err := json.Marshal(task)
	require.NoError(t, err)
	assert.NotContains(t, string(data), req.Body)
	assert.Contains(t, string(data), req.Digest())
	files, err := req.files()
	require.NoError(t, err)
	assert.Equal(t, req.Body, files["payload"])
	assert.NotContains(t, files["run.yml"], req.Body)
	assert.Contains(t, files["inventory.yml"], "ansible_user: ansible")
	assert.Contains(t, files["inventory.yml"], "ansible_connection: ssh")
	for key, change := range map[string]func(*Request){
		"no confirmation": func(r *Request) { r.Confirmed = false },
		"loopback":        func(r *Request) { r.Targets[0].IP = "127.0.0.1" },
		"public":          func(r *Request) { r.Targets[0].IP = "192.0.2.1" },
		"duplicate":       func(r *Request) { r.Targets = append(r.Targets, r.Targets[0]) },
		"no target":       func(r *Request) { r.Targets = nil },
		"too long":        func(r *Request) { r.Body = strings.Repeat("x", 65537) },
		"timeout":         func(r *Request) { r.Timeout = -1 },
		"parallel":        func(r *Request) { r.Concurrency = 21 },
	} {
		t.Run(key, func(t *testing.T) {
			bad := sample()
			change(&bad)
			_, err := bad.Task(Grant{}, 42)
			require.Error(t, err)
		})
	}
}

func TestSyntaxDoesNotRun(t *testing.T) {
	path := t.TempDir() + "/unexpected"
	assert.True(t, Syntax(t.Context(), "echo hello > "+path))
	assert.NoFileExists(t, path)
	assert.False(t, Syntax(t.Context(), "if then"))
}

type sealed struct {
	db.ScriptStore
	rows []db.ScriptRecord
}

func (s *sealed) SaveScriptRecord(_, _ int, item db.ScriptRecord, _ int64) error {
	s.rows = append(s.rows, item)
	return nil
}
func (s *sealed) ScriptRecords(_, _ int, _ int64, _ ...int) ([]db.ScriptRecord, error) {
	return s.rows, nil
}

func TestProtectedResults(t *testing.T) {
	old := util.Config
	t.Cleanup(func() { util.Config = old })
	util.Config = &util.ConfigType{}
	store := new(sealed)
	req := sample()
	task, err := req.Task(Grant{Project: 30}, 40)
	require.NoError(t, err)
	task.ID, task.Created = 20, time.Now()
	require.Error(t, Save(store, task, 0, req))
	util.Config.AccessKeyEncryption = base64.StdEncoding.EncodeToString(make([]byte, 32))
	require.NoError(t, Save(store, task, 0, req))
	require.NoError(t, Save(store, task, 1, Output{Index: 1, Stdout: "private-output"}))
	assert.NotContains(t, store.rows[0].Ciphertext, req.Body)
	assert.NotContains(t, store.rows[1].Ciphertext, "private-output")
	got, outputs, err := Read(store, task)
	require.NoError(t, err)
	assert.Equal(t, req, got)
	require.Len(t, outputs, 1)
	assert.Equal(t, "private-output", outputs[0].Stdout)
	task.ProjectID++
	_, _, err = Read(store, task)
	require.Error(t, err)
	task.ProjectID--
	task.Params[Marker] = "changed"
	_, _, err = Read(store, task)
	require.Error(t, err)
}

type scopeStore struct {
	db.Store
	template  db.Template
	inventory db.Inventory
}

func (s scopeStore) GetUser(id int) (db.User, error)             { return db.User{ID: id, Admin: true}, nil }
func (s scopeStore) GetTemplate(_, _ int) (db.Template, error)   { return s.template, nil }
func (s scopeStore) GetInventory(_, _ int) (db.Inventory, error) { return s.inventory, nil }

func TestScriptScopeRequiresLiveGrantAndFixedResources(t *testing.T) {
	old := util.Config
	t.Cleanup(func() { util.Config = old })
	util.Config = &util.ConfigType{AccessKeyEncryption: base64.StdEncoding.EncodeToString(make([]byte, 32))}
	const grants = `[{"project_id":2,"template_id":3,"inventory_id":4,"ssh_key_id":5,"user_ids":[6]}]`
	t.Setenv("SEMAPHORE_SCRIPT_GRANTS", grants)
	s := scopeStore{
		template:  db.Template{ID: 3, ProjectID: 2, App: db.AppAnsible, Type: db.TemplateTask, InventoryID: new(4), TaskParams: db.MapStringAnyField{"allow_override_limit": true}},
		inventory: db.Inventory{ID: 4, ProjectID: 2, Type: db.InventoryBCC, SSHKeyID: new(5)},
	}
	grant, ok := Scope(s, 2, 6)
	require.True(t, ok)
	assert.Empty(t, grant.Users)
	_, ok = Scope(s, 2, 7)
	assert.False(t, ok)
	_, ok = Scope(s, 7, 6)
	assert.False(t, ok)
	for name, change := range map[string]func(*scopeStore){
		"different key":     func(s *scopeStore) { s.inventory.SSHKeyID = new(8) },
		"become":            func(s *scopeStore) { s.inventory.BecomeKeyID = new(8) },
		"changed inventory": func(s *scopeStore) { s.template.InventoryID = new(8) },
		"override":          func(s *scopeStore) { s.template.AllowOverrideArgsInTask = true },
	} {
		t.Run(name, func(t *testing.T) {
			copyStore := s
			change(&copyStore)
			_, allowed := Scope(copyStore, 2, 6)
			assert.False(t, allowed)
		})
	}
	t.Setenv("SEMAPHORE_SCRIPT_GRANTS", "[]")
	_, ok = Scope(s, 2, 6)
	assert.False(t, ok)
}
