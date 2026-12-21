package db

import "context"

// The public feed is shared. Host evidence is always fetched within a project.
type RockyFeed struct {
	Running    bool   `json:"running"`
	Total      int    `json:"total"`
	LeaseUntil int64  `json:"lease_until,omitempty"`
	RetryAt    int64  `json:"retry_at,omitempty"`
	Failures   int    `json:"failures,omitempty"`
	Error      string `json:"error,omitempty"`
	HTTPStatus int    `json:"http_status,omitempty"`
	Revision   int    `json:"-"`
	Updated    int64  `json:"updated"`
	Attempt    int64  `json:"attempt"`
	Next       int    `json:"next"`
	Pages      int    `json:"pages"`
	Failed     bool   `json:"failed"`
	Completed  int64  `json:"completed"`
}

type RockyFix struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Arch    string `json:"arch"`
}

type RockyAdvisory struct {
	ID         string     `json:"id"`
	Title      string     `json:"title"`
	Severity   string     `json:"severity"`
	Major      int        `json:"major"`
	Published  int64      `json:"published"`
	CVEs       []string   `json:"cves"`
	Fixes      []RockyFix `json:"fixes,omitempty"`
	Count      int        `json:"count"`
	Digest     string     `json:"digest"`
	Incomplete bool       `json:"incomplete"`
	Reboot     bool       `json:"reboot"`
	Restart    bool       `json:"restart"`
}

type RockyFilter struct {
	Search, Severity string
	Major, Offset    int
}
type RockyPage struct {
	Feed   RockyFeed       `json:"feed"`
	Items  []RockyAdvisory `json:"items"`
	Counts map[string]int  `json:"counts"`
}

type RockyStore interface {
	ListRockyDaily() ([]RockyDaily, error)
	GetRockyDaily(int) (RockyDaily, error)
	GetRockyReport(int) (string, error)
	SaveRockyDaily(RockyDaily, *string) error
	WalkRockyAdvisories(context.Context, func(RockyAdvisory) error) error
	GetRockyFeed() (RockyFeed, error)
	SaveRockyFeed(feed RockyFeed, items []RockyAdvisory) error
	GetRockyAdvisory(id string, major int) (RockyAdvisory, error)
	ListRockyAdvisories(f RockyFilter) (RockyPage, error)
}

// Report is stored separately so schedule polling never loads host evidence.
type RockyDaily struct {
	Project  int    `db:"project_id"`
	Revision int    `db:"revision"`
	Payload  string `db:"payload"`
}
