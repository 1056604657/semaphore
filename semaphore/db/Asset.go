package db

// Package lists can be much larger than the whole inventory summary.
type AssetStore interface {
	GetAssetSnapshot(projectID, inventoryID int) (AssetSnapshot, error)
	SaveAssetSnapshot(inv Inventory, snapshot AssetSnapshot, packages map[string]string, taskID int) error
	GetAssetPackages(projectID, inventoryID int, key string, taskID int) (string, error)
}

type AssetSnapshot struct {
	Revision int    `db:"revision"`
	Payload  string `db:"payload"`
}

type AssetConflict struct{}

func (AssetConflict) Error() string        { return "inventory assets changed during update" }
func (AssetConflict) Is(target error) bool { return target == ErrInvalidOperation }
