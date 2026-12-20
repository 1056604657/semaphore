package db

// Slot zero is the sealed submission. Each host has one immutable result slot.
type ScriptRecord struct {
	Slot       int    `db:"slot"`
	Ciphertext string `db:"ciphertext"`
}

type ScriptStore interface {
	ClaimScript(project, task int, now int64) (bool, error)
	SaveScriptRecord(project, task int, record ScriptRecord, expires int64) error
	ScriptRecords(project, task int, now int64, seen ...int) ([]ScriptRecord, error)
	DeleteExpiredScripts(now int64) error
}
