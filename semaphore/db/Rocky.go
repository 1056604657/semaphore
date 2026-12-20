package db

// The public feed is shared. Host evidence is always fetched within a project.
type RockyFeed struct {
	Revision  int   `json:"-"`
	Updated   int64 `json:"updated"`
	Attempt   int64 `json:"attempt"`
	Next      int   `json:"next"`
	Pages     int   `json:"pages"`
	Failed    bool  `json:"failed"`
	Completed int64 `json:"completed"`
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
	GetRockyFeed() (RockyFeed, error)
	SaveRockyFeed(feed RockyFeed, items []RockyAdvisory) error
	GetRockyAdvisory(id string, major int) (RockyAdvisory, error)
	ListRockyAdvisories(f RockyFilter) (RockyPage, error)
}
