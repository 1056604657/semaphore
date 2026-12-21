package rocky

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/pkg/task_logger"
	"github.com/semaphoreui/semaphore/services/assets"
	"github.com/semaphoreui/semaphore/services/bcc"
	log "github.com/sirupsen/logrus"
)

const (
	FeedStep = iota
	AssetsStep
	InspectionStep
	ReportStep
	stepCount
	InspectionMarker    = "rocky_daily_inspection"
	SystemCheckPlaybook = "playbooks/inspection.yml"
)

type Timer struct {
	Enabled bool   `json:"enabled"`
	Time    string `json:"time"`
}

type Settings struct {
	Timers    []Timer `json:"timers"`
	Templates []int   `json:"templates"`
}

type Step struct {
	Day     string `json:"day,omitempty"`
	Status  string `json:"status,omitempty"`
	Started int64  `json:"started,omitempty"`
	Tasks   []int  `json:"tasks,omitempty"`
	Partial bool   `json:"partial,omitempty"`
}

type ManualRun struct {
	ID        string          `json:"id"`
	User      int             `json:"user"`
	Requested int64           `json:"requested"`
	Templates []int           `json:"templates,omitempty"`
	Bindings  map[int]string  `json:"bindings,omitempty"`
	Steps     [stepCount]Step `json:"steps"`
}

type Daily struct {
	SystemCheck bool       `json:"system_check,omitempty"`
	Manual      *ManualRun `json:"manual,omitempty"`
	Settings
	Owner    int             `json:"owner"`
	Saved    int64           `json:"saved"`
	Steps    [stepCount]Step `json:"steps"`
	Bindings map[int]string  `json:"bindings,omitempty"`
}

func ParseDaily(row db.RockyDaily) (d Daily, err error) {
	if row.Revision == 0 {
		d.Templates = []int{}
		for i := 1; i <= stepCount; i++ {
			d.Timers = append(d.Timers, Timer{Time: fmt.Sprintf("%02d:00", i)})
		}
		return
	}
	err = json.Unmarshal([]byte(row.Payload), &d)
	if err == nil && len(d.Timers) != stepCount {
		err = db.ErrInvalidOperation
	}
	return
}

func (d Daily) save(store db.RockyStore, row db.RockyDaily, report *string) error {
	payload, err := json.Marshal(d)
	if err != nil {
		return err
	}
	row.Payload = string(payload)
	return store.SaveRockyDaily(row, report)
}

func manager(store db.Store, project, user int) (db.User, bool) {
	u, err := store.GetUser(user)
	if err != nil {
		return u, false
	}
	if u.Admin {
		return u, true
	}
	m, err := store.GetProjectMember(project, user)
	if err != nil {
		return u, false
	}
	var perms db.ProjectUserPermission
	for _, r := range m.Roles {
		perms |= r.Permissions
	}
	for _, r := range m.MappedRoles {
		perms |= r.RolePermissions
	}
	const required = db.CanManageProjectResources | db.CanReadProject
	return u, perms&required == required
}

// Bind the scheduled scope to the exact account configuration and SSH key.
// A template change must never redirect an existing grant to another fleet.
func binding(store db.Store, project, user, id int) (db.Inventory, string, error) {
	tpl, err := store.GetTemplate(project, id)
	if err != nil || tpl.InventoryID == nil || tpl.RunnerTag != nil || tpl.Type != db.TemplateTask || tpl.Playbook != SystemCheckPlaybook || bcc.CheckTemplate(tpl) != nil || !bcc.Authorized(store, db.Task{UserID: &user, TemplateID: id, ProjectID: project}) {
		return db.Inventory{}, "", db.ErrInvalidOperation
	}
	inv, err := store.GetInventory(project, *tpl.InventoryID)
	cfg, parseErr := bcc.Resolve(store, inv)
	if err != nil || inv.Type != db.InventoryBCC || inv.SSHKeyID == nil || inv.RunnerTag != nil || parseErr != nil || cfg.Demo {
		return inv, "", db.ErrInvalidOperation
	}
	key, err := store.GetAccessKey(project, *inv.SSHKeyID)
	if err != nil || key.Type != db.AccessKeySSH {
		return inv, "", db.ErrInvalidOperation
	}
	_, hash, err := inspectionSource(store, tpl, inv)
	return inv, hash, err
}

// Saving a plan grants access to the chosen branch, including future reviewed
// commits. A different repository, branch or playbook needs a new grant.
func inspectionSource(store db.Store, tpl db.Template, inv db.Inventory) (db.Repository, string, error) {
	if inv.SSHKeyID == nil || tpl.Playbook != SystemCheckPlaybook || tpl.ProjectID != inv.ProjectID || tpl.InventoryID == nil || *tpl.InventoryID != inv.ID {
		return db.Repository{}, "", db.ErrInvalidOperation
	}
	repo, err := store.GetRepository(inv.ProjectID, tpl.RepositoryID)
	if err != nil || repo.ProjectID != inv.ProjectID || repo.ID != tpl.RepositoryID || repo.GetType() == db.RepositoryLocal || repo.GitURL == "" {
		return db.Repository{}, "", db.ErrInvalidOperation
	}
	if !repo.Monorepo && tpl.GitBranch != nil && *tpl.GitBranch != "" {
		repo.GitBranch = *tpl.GitBranch
	}
	if repo.GitBranch == "" {
		return db.Repository{}, "", db.ErrInvalidOperation
	}
	raw, err := json.Marshal([]any{tpl.ProjectID, tpl.ID, tpl.Playbook, repo.ID, repo.GitURL, repo.GitBranch, repo.SSHKeyID, inv.ID, *inv.SSHKeyID, inv.Inventory})
	if err != nil {
		return db.Repository{}, "", err
	}
	return repo, fmt.Sprintf("%x", sha256.Sum256(raw)), nil
}

// Check the exact repository and template the worker will use, even if they
// were loaded at different times during task preparation.
func InspectionRepository(store db.Store, task db.Task, tpl db.Template, inv db.Inventory) (db.Repository, error) {
	if !AuthorizedInspection(store, task, &inv) || task.TemplateID != tpl.ID || task.Playbook != "" && task.Playbook != SystemCheckPlaybook || task.GitBranch != nil || task.CommitHash != nil {
		return db.Repository{}, db.ErrInvalidOperation
	}
	repo, hash, err := inspectionSource(store, tpl, inv)
	marker, _ := task.Params[InspectionMarker].(string)
	if err != nil || !strings.HasSuffix(marker, hash) {
		return db.Repository{}, db.ErrInvalidOperation
	}
	return repo, nil
}

func scope(store db.Store, project, user int, templates []int) (map[int]string, error) {
	if len(templates) == 0 {
		return nil, db.ErrInvalidOperation
	}
	bindings := map[int]string{}
	seen := map[int]bool{}
	for _, id := range templates {
		inv, hash, err := binding(store, project, user, id)
		if err != nil || seen[inv.ID] {
			return nil, db.ErrInvalidOperation
		}
		seen[inv.ID] = true
		bindings[id] = hash
	}
	return bindings, nil
}

func (step Step) active() bool {
	return step.Status == "pending" || step.Status == "running" || step.Status == "queued"
}

func (d Daily) Busy() bool {
	return slices.ContainsFunc(d.Steps[:], Step.active) || (d.Manual != nil && slices.ContainsFunc(d.Manual.Steps[:], Step.active))
}

// Requests use a separate grant and cursor. Running an action must not enable
// a timer, change its owner, or consume the scheduled occurrence for today.
func RequestRun(store db.Store, row db.RockyDaily, user int, action string, templates []int, confirm bool, now time.Time) error {
	d, err := ParseDaily(row)
	if err != nil {
		return err
	}
	if d.Busy() {
		return db.ErrInvalidOperation
	}
	if _, ok := manager(store, row.Project, user); !ok {
		return db.ErrInvalidOperation
	}
	m := &ManualRun{ID: fmt.Sprintf("manual:%d:", row.Revision+1), User: user, Requested: now.UnixMilli()}
	for i, name := range []string{"feed", "assets", "inspection", "report"} {
		if action == "all" || name == action {
			m.Steps[i].Status = "pending"
		} else if d.Manual != nil && d.Manual.Steps[i].Started > 0 {
			// Retain the last completed result for other rows, never their grants.
			m.Steps[i] = d.Manual.Steps[i]
		}
	}
	if !slices.ContainsFunc(m.Steps[:], Step.active) {
		return db.ErrInvalidOperation
	}
	if m.Steps[InspectionStep].active() {
		if !confirm {
			return db.ErrInvalidOperation
		}
		m.Bindings, err = scope(store, row.Project, user, templates)
		if err != nil {
			return err
		}
		m.Templates = templates
	} else if len(templates) > 0 {
		return db.ErrInvalidOperation
	}
	d.Manual = m
	return d.save(store, row, nil)
}

func Configure(store db.Store, row db.RockyDaily, user int, s Settings, now time.Time) error {
	d, err := ParseDaily(row)
	if err != nil {
		return err
	}
	if len(s.Timers) != stepCount {
		return db.ErrInvalidOperation
	}
	last := ""
	for _, t := range s.Timers {
		value, e := time.Parse("15:04", t.Time)
		if e != nil || value.Format("15:04") != t.Time || t.Enabled && t.Time <= last {
			return db.ErrInvalidOperation
		}
		if t.Enabled {
			last = t.Time
		}
	}
	if _, ok := manager(store, row.Project, user); !ok {
		return db.ErrInvalidOperation
	}
	if d.Busy() {
		return db.ErrInvalidOperation
	}
	d.Bindings = nil
	if s.Timers[InspectionStep].Enabled {
		d.Bindings, err = scope(store, row.Project, user, s.Templates)
		if err != nil {
			return err
		}
	}
	d.SystemCheck = s.Timers[InspectionStep].Enabled
	d.Settings = s
	d.Saved = now.UnixMilli()
	d.Owner = user
	return d.save(store, row, nil)
}

func ManualInspection(task db.Task) bool {
	marker, _ := task.Params[InspectionMarker].(string)
	return strings.HasPrefix(marker, "manual:")
}

func AuthorizedInspection(store db.Store, task db.Task, loaded *db.Inventory) bool {
	if task.UserID == nil {
		return false
	}
	row, err := store.GetRockyDaily(task.ProjectID)
	if err != nil {
		return false
	}
	d, err := ParseDaily(row)
	if err != nil {
		return false
	}
	owner, expected := d.Owner, d.Bindings[task.TemplateID]
	prefix := ""
	if ManualInspection(task) {
		m := d.Manual
		if m == nil {
			return false
		}
		step := m.Steps[InspectionStep]
		if step.Status != "running" && step.Status != "queued" {
			return false
		}
		if step.Status == "queued" && !slices.Contains(step.Tasks, task.ID) {
			return false
		}
		owner, expected, prefix = m.User, m.Bindings[task.TemplateID], m.ID
	} else if !d.Timers[InspectionStep].Enabled {
		return false
	}
	if owner != *task.UserID || expected == "" || task.Params[InspectionMarker] != prefix+expected {
		return false
	}
	if _, ok := manager(store, row.Project, owner); !ok {
		return false
	}
	inv, hash, err := binding(store, row.Project, owner, task.TemplateID)
	if loaded != nil && (inv.ID != loaded.ID || inv.Inventory != loaded.Inventory || loaded.SSHKeyID == nil || inv.SSHKeyID == nil || *loaded.SSHKeyID != *inv.SSHKeyID) {
		return false
	}
	return err == nil && hash == expected
}

type Enqueue func(context.Context, db.Task, db.User) (db.Task, error)

type Scheduler struct {
	Store   db.Store
	Decrypt bcc.Decryptor
	Queue   Enqueue
}

func (s Scheduler) Run(ctx context.Context) {
	ticker := time.NewTicker(4 * time.Second)
	defer ticker.Stop()
	for {
		rows, err := s.Store.ListRockyDaily()
		if err != nil {
			log.Warn("Cannot read Rocky daily plans")
		}
		for _, row := range rows {
			if ctx.Err() != nil {
				return
			}
			if err = s.tick(ctx, row, time.Now()); err != nil {
				log.WithField("project", row.Project).Warn("Rocky daily plan changed or unavailable")
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Claim each stage by project and local date. Do not replay a possibly
// dispatched SSH task after a crash, or catch it up during business hours.
func (s Scheduler) tick(ctx context.Context, row db.RockyDaily, now time.Time) error {
	d, err := ParseDaily(row)
	if err != nil {
		return err
	}
	local := now.In(time.FixedZone("UTC+8", 8*3600))
	date := local.Format("2006-01-02")
	// Finish any active work before claiming another step, including across midnight.
	if m := d.Manual; m != nil {
		for i := range m.Steps {
			step := &m.Steps[i]
			if !step.active() {
				continue
			}
			if step.Status != "pending" {
				return s.monitor(row, &d, i, step, now)
			}
			*step = Step{Day: date, Started: now.UnixMilli(), Status: "running"}
			if now.Sub(time.UnixMilli(m.Requested)) >= 3*time.Hour {
				step.Status = "timeout"
				return d.finish(s.Store, row, step, nil)
			}
			return s.start(ctx, row, &d, i, step, m.User)
		}
	}
	for i := range d.Steps {
		if d.Steps[i].active() {
			return s.monitor(row, &d, i, &d.Steps[i], now)
		}
	}
	for i, t := range d.Timers {
		step := &d.Steps[i]
		if !t.Enabled || step.Day == date || local.Format("15:04") < t.Time {
			continue
		}
		due, _ := time.ParseInLocation("2006-01-02 15:04", date+" "+t.Time, local.Location())
		if due.UnixMilli() < d.Saved {
			continue
		}
		*step = Step{Day: date, Status: "running", Started: now.UnixMilli()}
		if i == InspectionStep && local.Sub(due) >= time.Hour {
			step.Status = "missed"
			return d.save(s.Store, row, nil)
		}
		return s.start(ctx, row, &d, i, step, d.Owner)
	}
	return nil
}

func (s Scheduler) monitor(row db.RockyDaily, d *Daily, i int, step *Step, now time.Time) error {
	if now.Sub(time.UnixMilli(step.Started)) > 3*time.Hour {
		step.Status = "timeout"
	} else if step.Status == "queued" {
		step.Status = s.check(row.Project, i, *step)
	}
	if step.active() {
		return nil
	}
	return d.finish(s.Store, row, step, nil)
}

func (s Scheduler) start(ctx context.Context, row db.RockyDaily, d *Daily, i int, step *Step, user int) error {
	if err := d.save(s.Store, row, nil); err != nil {
		return err
	}
	row.Revision++
	owner, ok := manager(s.Store, row.Project, user)
	var report *string
	if !ok {
		step.Status = "permission"
	} else {
		work, cancel := context.WithTimeout(ctx, 20*time.Minute)
		defer cancel()
		step.Status, report = s.execute(work, row.Project, i, d, step, owner)
	}
	return d.finish(s.Store, row, step, report)
}

func (d *Daily) finish(store db.RockyStore, row db.RockyDaily, step *Step, report *string) error {
	if m := d.Manual; m != nil && !step.active() {
		if step.Status != "success" && step.Status != "partial" {
			for i := range m.Steps {
				if m.Steps[i].Status == "pending" {
					m.Steps[i].Status = "skipped"
				}
			}
		}
		if !slices.ContainsFunc(m.Steps[:], Step.active) {
			m.Bindings = nil
			m.Templates = nil
		}
	}
	return d.save(store, row, report)
}

func (s Scheduler) check(project, i int, step Step) string {
	if i == FeedStep {
		f, err := s.Store.GetRockyFeed()
		if err != nil || f.Running {
			return "queued"
		}
		if f.Failed || f.Completed == 0 {
			return "failed"
		}
		return "success"
	}
	for _, id := range step.Tasks {
		t, err := s.Store.GetTask(project, id)
		if err != nil {
			step.Partial = true
			continue
		}
		if !t.Status.IsFinished() {
			return "queued"
		}
		if t.Status != task_logger.TaskSuccessStatus {
			step.Partial = true
		}
	}
	if step.Partial {
		return "partial"
	}
	return "success"
}

func (s Scheduler) execute(ctx context.Context, project, i int, d *Daily, step *Step, user db.User) (string, *string) {
	manual := d.Manual != nil && step == &d.Manual.Steps[i]
	switch i {
	case FeedStep:
		f, err := s.Store.GetRockyFeed()
		if err != nil {
			return "failed", nil
		}
		if !manual && !f.Running && !f.Failed && f.Completed >= step.Started-int64(time.Hour/time.Millisecond) {
			return "success", nil
		}
		if RequestSync(s.Store) != nil {
			return "failed", nil
		}
		return "queued", nil
	case AssetsStep:
		snap, err := assets.SyncProject(ctx, s.Store, project, s.Decrypt, user.ID)
		if err != nil {
			return "failed", nil
		}
		if len(snap.Failed) > 0 {
			step.Partial = true
			return "partial", nil
		}
		return "success", nil
	case InspectionStep:
		templates, bindings := d.Templates, d.Bindings
		if manual {
			templates, bindings = d.Manual.Templates, d.Manual.Bindings
		}
		seen := map[string]bool{}
		fleet, _, err := assets.LoadFleet(s.Store, project)
		if err != nil {
			return "failed", nil
		}
		for _, id := range templates {
			inv, hash, err := binding(s.Store, project, user.ID, id)
			if err != nil || hash != bindings[id] {
				step.Partial = true
				continue
			}
			cfg, err := bcc.Resolve(s.Store, inv)
			if err != nil {
				step.Partial = true
				continue
			}
			snapshot := fleet.View(cfg)
			for k := range snapshot.Rows {
				if seen[k] {
					delete(snapshot.Rows, k)
				}
			}
			if len(snapshot.Rows) == 0 && len(snapshot.Failed) == 0 {
				continue
			}
			now := time.Now()
			task, partial := inspectionTask(project, id, hash, snapshot, now)
			if partial {
				step.Partial = true
			}
			if task == nil {
				continue
			}
			if manual {
				task.Params[InspectionMarker] = d.Manual.ID + hash
				task.Message = "Manual System Check"
			}
			queued, e := s.Queue(ctx, *task, user)
			if e != nil {
				step.Partial = true
				continue
			}
			for k, h := range snapshot.Rows {
				if eligible(snapshot, h, now) {
					seen[k] = true
				}
			}
			step.Tasks = append(step.Tasks, queued.ID)
		}
		if len(step.Tasks) == 0 {
			return "failed", nil
		}
		return "queued", nil
	case ReportStep:
		return s.publish(ctx, project)
	}
	return "failed", nil
}

func eligible(snap assets.Snapshot, h *assets.Asset, now time.Time) bool {
	return h.State == "current" && h.Status == "Running" && h.Blocked == "" && snap.Current(h.Account+" / "+h.Region, now)
}

func inspectionTask(project, id int, hash string, snap assets.Snapshot, now time.Time) (*db.Task, bool) {
	if snap.Synced == nil || snap.Synced.After(now) || now.Sub(*snap.Synced) > 24*time.Hour || snap.Demo {
		return nil, true
	}
	partial := len(snap.Failed) > 0
	var names []string
	var targets []bcc.Target
	for _, h := range snap.Rows {
		if !eligible(snap, h, now) {
			partial = true
			continue
		}
		names = append(names, h.Hostname)
		targets = append(targets, h.Target)
	}
	if len(targets) == 0 || len(targets) > 1000 {
		return nil, true
	}
	return &db.Task{ProjectID: project, TemplateID: id, Message: "Scheduled System Check", Params: db.MapStringAnyField{InspectionMarker: hash, "limit": names, "bcc_targets": targets}}, partial
}
