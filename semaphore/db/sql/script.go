package sql

import "github.com/semaphoreui/semaphore/db"

func (d *SqlDb) SaveScriptRecord(project, task int, record db.ScriptRecord, expires int64) error {
	_, err := d.exec("insert into project__script_record (project_id,task_id,slot,expires_at_ms,ciphertext) values (?,?,?,?,?)", project, task, record.Slot, expires, record.Ciphertext)
	return err
}

func (d *SqlDb) ScriptRecords(project, task int, now int64) ([]db.ScriptRecord, error) {
	var records []db.ScriptRecord
	_, err := d.selectAll(&records, "select slot,ciphertext from project__script_record where project_id=? and task_id=? and expires_at_ms>? order by slot", project, task, now)
	return records, err
}

func (d *SqlDb) DeleteExpiredScripts(now int64) error {
	_, err := d.exec("delete from project__script_record where expires_at_ms<=?", now)
	return err
}

// A recovered queue entry must not repeat a script after a worker crash.
func (d *SqlDb) ClaimScript(project, task int, now int64) (bool, error) {
	r, err := d.exec(`update project__script_record set claimed=1
 where project_id=? and task_id=? and slot=0 and claimed=0 and expires_at_ms>?`, project, task, now)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n == 1, err
}
