package sql

import (
	"errors"

	"github.com/semaphoreui/semaphore/db"
)

func (d *SqlDb) GetCloudState(project int, kind string) (s db.AssetSnapshot, err error) {
	err = d.selectOne(&s, "select revision,payload from project__cloud_state where project_id=? and kind=?", project, kind)
	if errors.Is(err, db.ErrNotFound) {
		err = nil
	}
	return
}

func (d *SqlDb) GetCloudPackages(project int, key string, task int) (payload string, err error) {
	err = d.selectOne(&payload, "select payload from project__cloud_packages where project_id=? and asset_key=? and task_id=?", project, key, task)
	return
}

// Serialize initial creation as well as updates. A delayed task cannot commit
// measurements through a modified or deleted inventory.
func (d *SqlDb) SaveCloudState(project int, kind string, s db.AssetSnapshot, inv *db.Inventory, packages map[string]db.CloudPackages) error {
	tx, err := d.Sql().Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = d.execTx(tx, "update project set name=name where id=?", project); err != nil {
		return err
	}
	if inv != nil {
		var count int
		if _, err = d.execTx(tx, "update project__inventory set name=name where project_id=? and id=?", project, inv.ID); err != nil {
			return err
		}
		if err = tx.SelectOne(&count, d.PrepareQuery("select count(*) from project__inventory where project_id=? and id=? and type=? and inventory=?"), project, inv.ID, string(db.InventoryBCC), inv.Inventory); err != nil {
			return err
		}
		if count != 1 || inv.ProjectID != project {
			return db.ErrInvalidOperation
		}
	}
	var rev int
	if err = tx.SelectOne(&rev, d.PrepareQuery("select coalesce(max(revision),0) from project__cloud_state where project_id=? and kind=?"), project, kind); err != nil {
		return err
	}
	if rev != s.Revision {
		return db.AssetConflict{}
	}
	if rev == 0 {
		_, err = d.execTx(tx, "insert into project__cloud_state(project_id,kind,revision,payload) values(?,?,1,?)", project, kind, s.Payload)
	} else {
		_, err = d.execTx(tx, "update project__cloud_state set revision=revision+1,payload=? where project_id=? and kind=?", s.Payload, project, kind)
	}
	if err != nil {
		return err
	}
	for k, p := range packages {
		if _, err = d.execTx(tx, "delete from project__cloud_packages where project_id=? and asset_key=?", project, k); err != nil {
			return err
		}
		if _, err = d.execTx(tx, "insert into project__cloud_packages(project_id,asset_key,task_id,payload) values(?,?,?,?)", project, k, p.TaskID, p.Payload); err != nil {
			return err
		}
	}
	return tx.Commit()
}
