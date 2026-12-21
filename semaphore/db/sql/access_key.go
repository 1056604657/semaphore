package sql

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/Masterminds/squirrel"
	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/pkg/common_errors"
	"github.com/semaphoreui/semaphore/pkg/tz"
)

func (d *SqlDb) GetAccessKey(projectID int, accessKeyID int) (key db.AccessKey, err error) {
	err = d.getObject(projectID, db.AccessKeyProps, accessKeyID, &key)
	return
}

func (d *SqlDb) GetAccessKeyRefs(projectID int, keyID int) (refs db.ObjectReferrers, err error) {
	refs, err = d.getObjectRefs(projectID, db.AccessKeyProps, keyID)
	if err != nil {
		return
	}
	cloud, managed, err := d.bccRefs(projectID, keyID)
	if err != nil {
		return
	}
	refs.Inventories = append(refs.Inventories, cloud...)
	refs.CloudAccounts = managed
	return
}

// Both inline inventories and managed cloud accounts refer to keys outside
// the standard SSH and become foreign keys.
func (d *SqlDb) GetBCCKeyRefs(projectID, keyID int) ([]db.ObjectReferrer, error) {
	inventories, managed, err := d.bccRefs(projectID, keyID)
	return append(inventories, managed...), err
}

func (d *SqlDb) bccRefs(projectID, keyID int) ([]db.ObjectReferrer, []db.ObjectReferrer, error) {
	inventories, err := d.GetInventories(projectID, db.RetrieveQueryParams{}, []db.InventoryType{db.InventoryBCC})
	if err != nil {
		return nil, nil, err
	}
	state, err := d.GetCloudState(projectID, "accounts")
	if err != nil {
		return nil, nil, err
	}
	type account struct {
		KeyID  int    `json:"key_id"`
		Name   string `json:"name"`
		Region string `json:"region"`
	}
	var accounts []account
	if state.Revision > 0 {
		if err = json.Unmarshal([]byte(state.Payload), &accounts); err != nil {
			return nil, nil, err
		}
	}
	var refs, managed []db.ObjectReferrer
	ids := map[string]bool{}
	for i, a := range accounts {
		if a.KeyID == keyID {
			managed = append(managed, db.ObjectReferrer{ID: i + 1, Name: a.Name + " / " + a.Region})
			ids[fmt.Sprintf("%d/%s", keyID, a.Region)] = true
		}
	}
	var all []db.ObjectReferrer
	for _, inv := range inventories {
		var cfg struct {
			Accounts []account `json:"accounts"`
			All      bool      `json:"all_accounts"`
			IDs      []string  `json:"source_ids"`
		}
		if err = json.Unmarshal([]byte(inv.Inventory), &cfg); err != nil {
			return nil, nil, err
		}
		ref := db.ObjectReferrer{ID: inv.ID, Name: inv.Name}
		if cfg.All {
			all = append(all, ref)
			continue
		}
		if slices.ContainsFunc(cfg.Accounts, func(a account) bool { return a.KeyID == keyID }) || slices.ContainsFunc(cfg.IDs, func(id string) bool { return ids[id] }) {
			refs = append(refs, ref)
		}
	}
	if len(refs)+len(managed) > 0 {
		refs = append(refs, all...)
	}
	return refs, managed, nil
}

func (d *SqlDb) GetAccessKeys(projectID int, options db.GetAccessKeyOptions, params db.RetrieveQueryParams) (keys []db.AccessKey, err error) {
	keys = make([]db.AccessKey, 0)

	q, err := d.makeObjectsQuery(projectID, db.AccessKeyProps, params)

	if err != nil {
		return
	}

	if err = options.Validate(); err != nil {
		return
	}

	if !options.IgnoreOwner {
		q = q.Where(squirrel.Eq{"pe.owner": options.Owner})
	}

	for _, f := range []struct {
		column string
		value  *int
	}{
		{"pe.environment_id", options.EnvironmentID},
		{"pe.storage_id", options.StorageID},
		{"pe.task_id", options.TaskID},
		{"pe.source_storage_id", options.SourceStorageID},
	} {
		if f.value != nil {
			q = q.Where(squirrel.Eq{f.column: *f.value})
		}
	}

	query, args, err := q.ToSql()

	if err != nil {
		return
	}

	_, err = d.selectAll(&keys, query, args...)

	for i := range keys {
		keys[i].Empty = keys[i].IsEmpty()
	}

	return
}

func (d *SqlDb) UpdateAccessKey(key db.AccessKey) error {
	err := key.Validate(key.OverrideSecret)

	if err != nil {
		return err
	}

	// Only an override changes the type, and a mapping is checked against the
	// type of its credential when it is stored. Without this the change is
	// accepted and the mapping fails when a task runs, far from the edit.
	if key.OverrideSecret && key.ProjectID != nil {
		if key.Type != db.AccessKeyLoginPassword || key.SourceStorageType != nil {
			refs, refErr := d.GetBCCKeyRefs(*key.ProjectID, key.ID)
			if refErr != nil {
				return refErr
			}
			if len(refs) != 0 {
				return common_errors.NewValidationError("BCC requires a local login/password credential")
			}
		}
		if err = d.verifyHostConfigsAcceptKey(key); err != nil {
			return err
		}
	}

	var res sql.Result

	var args []any
	query := "update access_key set name=?"
	args = append(args, key.Name)

	if key.Custodian != nil {
		query += ", custodian=?"
		args = append(args, key.Custodian)
	}
	if key.Purpose != nil {
		query += ", purpose=?"
		args = append(args, key.Purpose)
	}
	if key.RotateOn != nil {
		query += ", rotate_on=?"
		args = append(args, key.RotateOn)
	}

	if key.RemindDays != nil {
		query += ", remind_days=?"
		args = append(args, key.RemindDays)
	}

	if !key.IgnorePlain {
		query += ", plain=?"
		args = append(args, key.Plain)
	}

	if key.OverrideSecret {
		query += ", type=?, secret=?, source_storage_id=?, source_storage_key=?, source_storage_type=?"
		args = append(args, key.Type)
		args = append(args, key.Secret)
		args = append(args, key.SourceStorageID)
		args = append(args, key.SourceStorageKey)
		args = append(args, key.SourceStorageType)
	}

	query += " where id=?"
	args = append(args, key.ID)

	query += " and project_id=?"
	args = append(args, key.ProjectID)

	res, err = d.exec(query, args...)

	return validateMutationResult(res, err)
}

func (d *SqlDb) CreateAccessKey(key db.AccessKey) (newKey db.AccessKey, err error) {

	values := map[string]any{
		"name": key.Name, "type": key.Type, "project_id": key.ProjectID,
		"secret": key.Secret, "environment_id": key.EnvironmentID,
		"owner": key.Owner, "storage_id": key.StorageID,
		"source_storage_id": key.SourceStorageID, "source_storage_key": key.SourceStorageKey,
		"source_storage_type": key.SourceStorageType, "synchronized": key.Synchronized,
		"task_id": key.TaskID, "expire_at": key.ExpireAt,
	}
	if !key.IgnorePlain {
		values["plain"] = key.Plain
	}
	if key.Custodian != nil {
		values["custodian"] = key.Custodian
	}
	if key.Purpose != nil {
		values["purpose"] = key.Purpose
	}
	if key.RotateOn != nil {
		values["rotate_on"] = key.RotateOn
	}

	if key.RemindDays != nil {
		values["remind_days"] = key.RemindDays
	}

	query, args, err := squirrel.Insert("access_key").SetMap(values).ToSql()
	if err != nil {
		return
	}
	insertID, err := d.insert("id", query, args...)
	if err != nil {
		return
	}

	newKey = key
	newKey.ID = insertID
	return
}

func (d *SqlDb) DeleteAccessKey(projectID int, accessKeyID int) error {
	refs, err := d.GetBCCKeyRefs(projectID, accessKeyID)
	if err != nil {
		return err
	}
	if len(refs) > 0 {
		return db.ErrInvalidOperation
	}
	return d.deleteObject(projectID, db.AccessKeyProps, accessKeyID)
}

func (d *SqlDb) GetTaskAccessKey(projectID int, taskID int) (key db.AccessKey, err error) {
	err = d.selectOne(
		&key,
		"select * from access_key where project_id=? and owner=? and task_id=?",
		projectID,
		db.AccessKeyTaskSecret,
		taskID)

	if err == sql.ErrNoRows {
		err = db.ErrNotFound
	}

	return
}

func (d *SqlDb) DeleteTaskAccessKeys(projectID int, taskID int) error {
	_, err := d.exec(
		"delete from access_key where project_id=? and owner=? and task_id=?",
		projectID,
		db.AccessKeyTaskSecret,
		taskID)
	return err
}

func (d *SqlDb) DeleteExpiredTaskAccessKeys() error {
	// Do not delete keys for tasks that are still queued or running: an active
	// task with an expired key must fail dispatch with ErrAccessKeyExpired, not
	// silently run with empty survey variables after the row disappears.
	_, err := d.exec(
		`delete from access_key
		 where owner=?
		   and expire_at is not null
		   and expire_at < ?
		   and (
		     task_id is null
		     or exists (
		       select 1 from task t
		       where t.id = task_id
		         and t.project_id = access_key.project_id
		         and t.status in ('stopped', 'success', 'error')
		     )
		   )`,
		db.AccessKeyTaskSecret,
		tz.Now())
	return err
}

// verifyHostConfigsAcceptKey rejects a change to a credential which would leave
// a mapping pointing at a kind of key it can not use.
func (d *SqlDb) verifyHostConfigsAcceptKey(key db.AccessKey) error {
	hostConfigs, err := d.GetHostConfigs(*key.ProjectID, db.RetrieveQueryParams{})
	if err != nil {
		return err
	}

	for _, hostConfig := range hostConfigs {
		if hostConfig.SSHKeyID != key.ID {
			continue
		}

		if err = hostConfig.ValidateCredential(key.Type); err != nil {
			return common_errors.NewValidationError(
				"the mapping for " + hostConfig.Name + " uses this credential: " + err.Error())
		}
	}

	return nil
}
