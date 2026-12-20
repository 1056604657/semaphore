package db

// HostAudit snapshots names and cloud identity even when an inventory changes.
// No module arguments, stdout, exception text or free-form task names.
type HostAudit struct {
	Script      string     `json:"script,omitempty"`
	ExitCode    *int       `json:"exit_code,omitempty"`
	TaskID      int        `json:"task_id"`
	Index       int        `json:"index"`
	TemplateID  int        `json:"template_id"`
	InventoryID int        `json:"inventory_id"`
	UserID      int        `json:"user_id"`
	Actor       string     `json:"actor"`
	Playbook    string     `json:"playbook"`
	Commit      string     `json:"commit,omitempty"`
	Check       bool       `json:"check"`
	Instance    string     `json:"instance,omitempty"`
	Account     string     `json:"account,omitempty"`
	Region      string     `json:"region,omitempty"`
	Host        string     `json:"host"`
	IP          string     `json:"ip"`
	Started     int64      `json:"started"`
	Finished    int64      `json:"finished"`
	Outcome     string     `json:"outcome"`
	Reason      string     `json:"reason,omitempty"`
	Count       int        `json:"count"`
	Steps       []HostStep `json:"steps,omitempty"`
}

type HostStep struct {
	At        int64  `json:"at"`
	Action    string `json:"action"`
	Label     string `json:"label,omitempty"`
	Outcome   string `json:"outcome"`
	Reason    string `json:"reason,omitempty"`
	Delegated bool   `json:"delegated,omitempty"`
}

type HostAuditFilter struct {
	Search, Instance, Outcome string
	TaskID, Offset            int
	From, Until               int64
}

type HostAuditPage struct {
	Items  []HostAudit    `json:"items"`
	Counts map[string]int `json:"counts"`
}

const HostAuditLimit = 25

type HostAuditStore interface {
	SaveHostAudit(project int, rows []HostAudit) error
	ListHostAudit(project int, f HostAuditFilter) (HostAuditPage, error)
	GetHostAudit(project, task, index int) (HostAudit, error)
}
