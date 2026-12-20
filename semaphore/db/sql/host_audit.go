package sql

import (
	"encoding/json"
	"strings"

	"github.com/semaphoreui/semaphore/db"
)

func (d *SqlDb) SaveHostAudit(project int, rows []db.HostAudit) error {
	tx, err := d.Sql().Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	const query = `insert into project__host_audit
 (project_id,task_id,host_index,started_ms,outcome,instance_id,search_text,summary,steps)
 values (?,?,?,?,?,?,?,?,?)`
	for _, h := range rows {
		h.Count = len(h.Steps)
		steps, err := json.Marshal(h.Steps)
		if err != nil {
			return err
		}
		h.Steps = nil
		summary, err := json.Marshal(h)
		if err != nil {
			return err
		}
		search := strings.ToLower(strings.Join([]string{h.Host, h.IP, h.Instance, h.Account, h.Region, h.Actor, h.Playbook, h.Commit, h.Script}, " "))
		_, err = d.execTx(tx, query, project, h.TaskID, h.Index, h.Started, h.Outcome, h.Instance, search, string(summary), string(steps))
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (d *SqlDb) ListHostAudit(project int, f db.HostAuditFilter) (db.HostAuditPage, error) {
	page := db.HostAuditPage{Items: []db.HostAudit{}, Counts: map[string]int{}}
	where := " from project__host_audit where project_id=?"
	args := []any{project}
	add := func(clause string, value any) { where += " and " + clause; args = append(args, value) }
	if f.Search != "" {
		literal := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(strings.ToLower(f.Search))
		add("search_text like ? escape '!'", "%"+literal+"%")
	}
	if f.Instance != "" {
		add("instance_id=?", f.Instance)
	}
	if f.TaskID > 0 {
		add("task_id=?", f.TaskID)
	}
	if f.From > 0 {
		add("started_ms>=?", f.From)
	}
	if f.Until > 0 {
		add("started_ms<?", f.Until)
	}
	var counts []struct {
		Outcome string `db:"outcome"`
		Total   int    `db:"total"`
	}
	_, err := d.selectAll(&counts, "select outcome,count(*) as total"+where+" group by outcome", args...)
	if err != nil {
		return page, err
	}
	for _, c := range counts {
		page.Counts[c.Outcome] = c.Total
	}
	if f.Outcome != "" {
		add("outcome=?", f.Outcome)
	}
	var records []struct {
		Summary string `db:"summary"`
	}
	_, err = d.selectAll(&records, "select summary"+where+" order by started_ms desc,task_id desc,host_index asc limit ? offset ?", append(args, db.HostAuditLimit, f.Offset)...)
	if err != nil {
		return page, err
	}
	for _, r := range records {
		var item db.HostAudit
		if err = json.Unmarshal([]byte(r.Summary), &item); err != nil {
			return page, err
		}
		page.Items = append(page.Items, item)
	}
	return page, nil
}

func (d *SqlDb) GetHostAudit(project, task, index int) (h db.HostAudit, err error) {
	var r struct {
		Summary string `db:"summary"`
		Steps   string `db:"steps"`
	}
	err = d.selectOne(&r, "select summary,steps from project__host_audit where project_id=? and task_id=? and host_index=?", project, task, index)
	if err != nil {
		return
	}
	if err = json.Unmarshal([]byte(r.Summary), &h); err == nil {
		err = json.Unmarshal([]byte(r.Steps), &h.Steps)
	}
	return
}
