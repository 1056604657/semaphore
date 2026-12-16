package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/util"
)

const BCCInventoryPath = "ansible/inventory/cloud.py"

// InventoryOutput bounds the output of trusted inventory scripts. Never return
// stderr or command errors to the browser: SDK errors may include signed URLs.
func InventoryOutput(ctx context.Context, dir string, args []string, stdin []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", args...)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "PYTHONDONTWRITEBYTECODE=1"}
	cmd.Stdin = bytes.NewReader(stdin)
	cmd.WaitDelay = time.Second
	invalid := errors.New("inventory script failed")
	out, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return nil, invalid
	}
	const maxBytes = 32 << 20
	raw, err := io.ReadAll(io.LimitReader(out, maxBytes+1))
	if err != nil || len(raw) > maxBytes {
		cancel()
	}
	if waitErr := cmd.Wait(); waitErr != nil || err != nil || len(raw) > maxBytes || ctx.Err() != nil {
		return nil, invalid
	}
	return raw, nil
}

func ReadBCC(ctx context.Context, store db.AccessKeyManager, projectID int, account string) ([]byte, error) {
	invalid := errors.New("BCC Key Store configuration unavailable")
	if util.Config.ActiveAccessKeyID() == "" {
		return nil, invalid
	}
	keys, err := store.GetAccessKeys(projectID, db.GetAccessKeyOptions{}, db.RetrieveQueryParams{})
	if err != nil {
		return nil, invalid
	}
	var secret *string
	for _, key := range keys {
		if key.Name != "BAIDU_ACCOUNT" {
			continue
		}
		if secret != nil || key.Type != db.AccessKeyString || key.Owner != db.AccessKeyShared ||
			key.SourceStorageType != nil || key.Secret == nil || key.ProjectID == nil ||
			*key.ProjectID != projectID || key.ExpireAt != nil && !key.ExpireAt.After(time.Now()) {
			return nil, invalid
		}
		secret = key.Secret
	}
	if secret == nil {
		return nil, invalid
	}
	raw, err := util.Config.DecryptAccessSecret(*secret)
	if err != nil {
		return nil, invalid
	}
	credential, err := bccCredential(raw, account)
	if err != nil {
		return nil, invalid
	}
	return InventoryOutput(ctx, "/opt/bcc", []string{"-I", "cloud.py", "--list", "--account", account}, credential)
}

// Support one JSON object or a list of account maps in the existing Secret.
func bccCredential(raw []byte, account string) ([]byte, error) {
	var entries []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &entries); err != nil {
		var single map[string]json.RawMessage
		if err = json.Unmarshal(raw, &single); err != nil {
			return nil, errors.New("invalid BAIDU_ACCOUNT JSON")
		}
		entries = []map[string]json.RawMessage{single}
	}
	var selected json.RawMessage
	for _, entry := range entries {
		if value, ok := entry[account]; ok {
			if selected != nil {
				return nil, errors.New("duplicate BCC account")
			}
			selected = value
		}
	}
	if selected == nil {
		return nil, errors.New("missing BCC account")
	}
	return selected, nil
}

// A BCC alias always starts with the account. Reject unconfigured accounts
// before asking Key Store for their credentials.
func BCCAccount(options []db.SurveyVarEnumValue, selection string) string {
	account, _, ok := strings.Cut(selection, "__")
	if !ok || account == "" {
		return ""
	}
	for _, option := range options {
		if option.Value == "account_"+account {
			return account
		}
	}
	return ""
}

// Restrict the execution inventory itself to selected instances. No cloud
// credentials or arbitrary cloud metadata enter the playbook or runner.
func BCCSelection(raw []byte, account, selection string) (string, error) {
	var data struct {
		Meta struct {
			Vars map[string]struct {
				IP string `json:"ansible_host"`
			} `json:"hostvars"`
		} `json:"_meta"`
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		return "", err
	}
	hosts := map[string]map[string]string{}
	for _, alias := range strings.Split(selection, ",") {
		host := data.Meta.Vars[alias]
		if host.IP == "" || !strings.HasPrefix(alias, account+"__") {
			return "", errors.New("BCC host no longer available")
		}
		hosts[alias] = map[string]string{"ansible_host": host.IP}
	}
	inventory, err := json.Marshal(map[string]any{"all": map[string]any{"hosts": hosts}})
	return string(inventory), err
}

func BCCVariable(tpl db.Template) *db.SurveyVar {
	i := slices.IndexFunc(tpl.SurveyVars, func(v db.SurveyVar) bool { return v.Type == db.SurveyVarHosts && v.Name == "target" })
	if i < 0 {
		return nil
	}
	return &tpl.SurveyVars[i]
}
