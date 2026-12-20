package batch

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/semaphoreui/semaphore/util"
	"gopkg.in/yaml.v3"
)

// Parse only, without profiles, inherited environment or script arguments.
func Syntax(ctx context.Context, body string) bool {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", "--noprofile", "--norc", "-n", "-s")
	cmd.Env = []string{"LC_ALL=C"}
	cmd.Stdin = strings.NewReader(body)
	return cmd.Run() == nil
}

// The play, plugin, connection and file names are fixed. Script bytes are
// read as data by the file lookup, never interpolated into a play or command.
const play = `- hosts: managed
  gather_facts: false
  become: false
  serial: %d
  any_errors_fatal: %t
  tasks:
    - name: Managed Bash script
      ignore_errors: %t
      ignore_unreachable: %t
      ansible.builtin.command:
        argv: ["/usr/bin/timeout", "--kill-after=5", "%d", "/bin/bash", "--noprofile", "--norc", "-s"]
        stdin: "{{ lookup('ansible.builtin.file', 'payload', rstrip=False) }}"
        stdin_add_newline: false
`

// Only this stdout callback can emit structured results. No raw Ansible
// output, task arguments, connection diagnostics or exception text is logged.
const callback = `import json, time
from ansible.plugins.callback import CallbackBase

class CallbackModule(CallbackBase):
    CALLBACK_VERSION = 2.0
    CALLBACK_TYPE = 'stdout'
    CALLBACK_NAME = 'batch_results'

    def __init__(self, *args, **kwargs):
        super().__init__(*args, **kwargs)
        self.starts = {}

    def v2_runner_on_start(self, host, task):
        self.starts[host.get_name()] = int(time.time()*1000)

    def report(self, result, status):
        name = result._host.get_name()
        data = result._result
        out = str(data.get('stdout') or '')
        err = str(data.get('stderr') or '')
        now = int(time.time()*1000)
        record = dict(index=int(name[1:]), status=status, code=data.get('rc'),
                      stdout=out[:8192], stderr=err[:8192],
                      truncated=len(out)>8192 or len(err)>8192,
                      started=self.starts.get(name, now), finished=now)
        print('BATCH ' + json.dumps(record, ensure_ascii=False), flush=True)

    def v2_runner_on_ok(self, result, **kwargs):
        self.report(result, 'ok')

    def v2_runner_on_failed(self, result, **kwargs):
        self.report(result, 'failed')

    def v2_runner_on_unreachable(self, result, **kwargs):
        self.report(result, 'unreachable')
`

func (s Request) files() (map[string]string, error) {
	hosts := map[string]map[string]string{}
	for i, h := range s.Targets {
		hosts[fmt.Sprintf("h%04d", i+1)] = map[string]string{"ansible_connection": "ssh", "ansible_user": "ansible", "ansible_host": h.IP}
	}
	inv, err := yaml.Marshal(map[string]any{"managed": map[string]any{"hosts": hosts}})
	return map[string]string{
		"ansible.cfg": "[defaults]\n", "inventory.yml": string(inv), "payload": s.Body, "batch_results.py": callback,
		"run.yml": fmt.Sprintf(play, s.Concurrency, !s.Continue, s.Continue, s.Continue, s.Timeout),
	}, err
}

func (s Request) Run(ctx context.Context, agent string, save func(Output) error) error {
	if agent == "" {
		return errors.New("SSH agent required")
	}
	dir, err := os.MkdirTemp("", "managed-batch-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	files, err := s.files()
	if err != nil {
		return err
	}
	for name, data := range files {
		if err = os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ansible-playbook", "-i", "inventory.yml", "--forks", strconv.Itoa(s.Concurrency), "run.yml")
	cmd.Dir = dir
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = 5 * time.Second
	cmd.SysProcAttr = util.Config.GetAppSysProcAttr()
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "LANG=C.UTF-8", "SSH_AUTH_SOCK=" + agent,
		"ANSIBLE_CONFIG=" + filepath.Join(dir, "ansible.cfg"), "ANSIBLE_HOST_KEY_CHECKING=True", "ANSIBLE_CALLBACK_PLUGINS=" + dir,
		"ANSIBLE_STDOUT_CALLBACK=batch_results", "ANSIBLE_NOCOLOR=1", "ANSIBLE_SSH_ARGS=-F /dev/null -o StrictHostKeyChecking=yes -o UserKnownHostsFile=/etc/ssh/company_known_hosts -o BatchMode=yes -o ForwardAgent=no -o ControlMaster=no"}
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	// Unblock the scanner even if a child inherited stdout and outlived Ansible.
	stopClose := context.AfterFunc(ctx, func() { _ = pipe.Close() })
	defer stopClose()
	scan := bufio.NewScanner(pipe)
	scan.Buffer(nil, 256<<10)
	failed := false
	seen := map[int]bool{}
	redact := regexp.MustCompile(`(?i)((?:passw(?:or)?d|secret|token|api[_-]?key|authorization|access[_-]?key)\s*["']?\s*[:=]\s*|bearer\s+)[^\r\n]+`)
	private := regexp.MustCompile(`(?s)-----BEGIN [^-]*PRIVATE KEY-----.*`)
	clean := func(value string) string {
		return private.ReplaceAllString(redact.ReplaceAllString(value, "${1}[redacted]"), "[redacted]")
	}
	for scan.Scan() {
		line, ok := strings.CutPrefix(scan.Text(), "BATCH ")
		if !ok {
			continue
		}
		var out Output
		if json.Unmarshal([]byte(line), &out) != nil || out.Index < 1 || out.Index > len(s.Targets) ||
			seen[out.Index] || (out.Status != "ok" && out.Status != "failed" && out.Status != "unreachable") ||
			(out.Status == "ok" && (out.Code == nil || *out.Code != 0)) {
			err = errors.New("invalid script result")
			break
		}
		seen[out.Index] = true
		failed = failed || out.Status != "ok"
		out.Stdout, out.Stderr = clean(out.Stdout), clean(out.Stderr)
		if err = save(out); err != nil {
			break
		}
	}
	if err != nil || scan.Err() != nil {
		cancel()
		_ = pipe.Close()
		_ = cmd.Wait()
		return errors.New("script result capture failed")
	}
	if cmd.Wait() != nil || failed || len(seen) != len(s.Targets) {
		return errors.New("script execution failed or incomplete")
	}
	return nil
}
