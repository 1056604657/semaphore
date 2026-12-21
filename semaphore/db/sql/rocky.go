package sql

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/semaphoreui/semaphore/db"
)

func (d *SqlDb) GetRockyFeed() (f db.RockyFeed, err error) {
	var r struct {
		Revision int    `db:"revision"`
		Payload  string `db:"payload"`
	}
	err = d.selectOne(&r, "select revision,payload from rocky_feed where id=1")
	if err == nil {
		err = json.Unmarshal([]byte(r.Payload), &f)
		f.Revision = r.Revision
	}
	return
}

// CAS the cursor and the page together so a slow HA peer cannot overwrite a
// newer refresh. Keep the old catalog available during upstream failures.
func (d *SqlDb) SaveRockyFeed(feed db.RockyFeed, items []db.RockyAdvisory) error {
	raw, err := json.Marshal(feed)
	if err != nil {
		return err
	}
	tx, err := d.Sql().Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := d.execTx(tx, "update rocky_feed set revision=revision+1,payload=? where id=1 and revision=?", string(raw), feed.Revision)
	if err != nil {
		return err
	}
	if n, e := res.RowsAffected(); e != nil || n != 1 {
		return db.ErrInvalidOperation
	}
	for _, a := range items {
		_, err = d.execTx(tx, "delete from rocky_advisory where advisory=? and major=?", a.ID, a.Major)
		if err != nil {
			return err
		}
		if a.Severity != "critical" && a.Severity != "important" {
			continue
		}
		data, err := json.Marshal(a)
		if err != nil {
			return err
		}
		terms := []string{a.ID, a.Title, strings.Join(a.CVEs, " ")}
		for _, fix := range a.Fixes {
			terms = append(terms, fix.Name)
		}
		a.Fixes = nil
		summary, err := json.Marshal(a)
		if err != nil {
			return err
		}
		_, err = d.execTx(tx, `insert into rocky_advisory(advisory,major,severity,published,search_text,summary,payload)
        values(?,?,?,?,?,?,?)`, a.ID, a.Major, a.Severity, a.Published, strings.ToLower(strings.Join(terms, " ")), string(summary), string(data))
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (d *SqlDb) GetRockyAdvisory(id string, major int) (a db.RockyAdvisory, err error) {
	var raw string
	err = d.selectOne(&raw, "select payload from rocky_advisory where advisory=? and major=?", id, major)
	if err == nil {
		err = json.Unmarshal([]byte(raw), &a)
	}
	return
}

func (d *SqlDb) ListRockyAdvisories(f db.RockyFilter) (p db.RockyPage, err error) {
	p.Feed, err = d.GetRockyFeed()
	if err != nil {
		return
	}
	p.Items = []db.RockyAdvisory{}
	p.Counts = map[string]int{}
	where := " from rocky_advisory where 1=1"
	var args []any
	if f.Major != 0 {
		where += " and major=?"
		args = append(args, f.Major)
	}
	if f.Search != "" {
		where += " and search_text like ? escape '!'"
		q := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(strings.ToLower(f.Search))
		args = append(args, "%"+q+"%")
	}
	var totals []struct {
		Severity string `db:"severity"`
		Total    int    `db:"total"`
	}
	_, err = d.selectAll(&totals, "select severity,count(*) as total"+where+" group by severity", args...)
	if err != nil {
		return
	}
	for _, v := range totals {
		p.Counts[v.Severity] = v.Total
	}
	if f.Severity != "" {
		where += " and severity=?"
		args = append(args, f.Severity)
	}
	var rows []struct {
		Summary string `db:"summary"`
	}
	_, err = d.selectAll(&rows, "select summary"+where+" order by published desc,advisory desc,major desc limit 20 offset ?", append(args, f.Offset)...)
	if err != nil {
		return
	}
	for _, row := range rows {
		var a db.RockyAdvisory
		if err = json.Unmarshal([]byte(row.Summary), &a); err != nil {
			return
		}
		p.Items = append(p.Items, a)
	}
	return
}

// Stream payloads once per project review, without loading the entire feed into memory.
func (d *SqlDb) WalkRockyAdvisories(ctx context.Context, visit func(db.RockyAdvisory) error) error {
	rows, err := d.Sql().Db.QueryContext(ctx, "select payload from rocky_advisory order by published desc,advisory,major")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var payload []byte
		var a db.RockyAdvisory
		if err = rows.Scan(&payload); err != nil {
			return err
		}
		if err = json.Unmarshal(payload, &a); err != nil {
			return err
		}
		if err = visit(a); err != nil {
			return err
		}
	}
	return rows.Err()
}
