package sql

import (
	"errors"

	"github.com/semaphoreui/semaphore/db"
)

func (d *SqlDb) GetAssetSnapshot(projectID, inventoryID int) (s db.AssetSnapshot, err error) {
	err = d.selectOne(&s, "select revision, payload from project__asset_snapshot where project_id=? and inventory_id=?", projectID, inventoryID)
	if errors.Is(err, db.ErrNotFound) {
		err = nil
	}
	return
}

func (d *SqlDb) GetAssetPackages(projectID, inventoryID int, key string, taskID int) (payload string, err error) {
	err = d.selectOne(&payload, "select payload from project__asset_packages where project_id=? and inventory_id=? and asset_key=? and task_id=?", projectID, inventoryID, key, taskID)
	return
}

// Serialize changes per inventory, including edits to the source bindings.
// A conflict must be merged with the newer snapshot by the caller.
func (d *SqlDb) SaveAssetSnapshot(inv db.Inventory, s db.AssetSnapshot, packages map[string]string, taskID int) error {
	tx, err := d.Sql().Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = d.execTx(tx, "update project__inventory set name=name where project_id=? and id=?", inv.ProjectID, inv.ID)
	if err != nil {
		return err
	}
	var current struct {
		Inventory string `db:"inventory"`
		Type      string `db:"type"`
	}
	err = tx.SelectOne(&current, d.PrepareQuery("select inventory, type from project__inventory where project_id=? and id=?"), inv.ProjectID, inv.ID)
	if err != nil {
		return err
	}
	if current.Type != string(db.InventoryBCC) || current.Inventory != inv.Inventory {
		return db.ErrInvalidOperation
	}
	if s.Revision == 0 {
		var count int
		err = tx.SelectOne(&count, d.PrepareQuery("select count(*) from project__asset_snapshot where project_id=? and inventory_id=?"), inv.ProjectID, inv.ID)
		if err != nil {
			return err
		}
		if count != 0 {
			return db.AssetConflict{}
		}
		_, err = d.execTx(tx, "insert into project__asset_snapshot(project_id,inventory_id,revision,payload) values(?,?,1,?)", inv.ProjectID, inv.ID, s.Payload)
		if err != nil {
			return err
		}
	} else {
		res, e := d.execTx(tx, "update project__asset_snapshot set revision=revision+1,payload=? where project_id=? and inventory_id=? and revision=?", s.Payload, inv.ProjectID, inv.ID, s.Revision)
		if e != nil {
			return e
		}
		n, e := res.RowsAffected()
		if e != nil {
			return e
		}
		if n != 1 {
			return db.AssetConflict{}
		}
	}
	for key, payload := range packages {
		_, err = d.execTx(tx, "delete from project__asset_packages where project_id=? and inventory_id=? and asset_key=?", inv.ProjectID, inv.ID, key)
		if err != nil {
			return err
		}
		_, err = d.execTx(tx, "insert into project__asset_packages(project_id,inventory_id,asset_key,task_id,payload) values(?,?,?,?,?)", inv.ProjectID, inv.ID, key, taskID, payload)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}
