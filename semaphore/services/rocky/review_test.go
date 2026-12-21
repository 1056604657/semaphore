package rocky

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/db/sql"
	"github.com/semaphoreui/semaphore/services/assets"
	"github.com/semaphoreui/semaphore/services/bcc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type testEvidence struct {
	db.AssetStore
	packages []assets.Package
}

func (s testEvidence) GetAssetPackages(int, int, string, int) (string, error) {
	raw, err := json.Marshal(s.packages)
	return string(raw), err
}

func TestAssess(t *testing.T) {
	now := time.Now()
	old := now.Add(-25 * time.Hour)
	for _, tc := range []struct {
		name, want string
		change     func(*assets.Asset, *assets.Package)
	}{
		{"older", "below", nil},
		{"equal", "fixed", func(_ *assets.Asset, p *assets.Package) { p.Version = "1:2-10.el9" }},
		{"vendor", "review", func(_ *assets.Asset, p *assets.Package) { p.Vendor = "other" }},
		{"stream", "review", func(_ *assets.Asset, p *assets.Package) { p.Version = "0:1-1.module+el9" }},
		{"wrong OS", "na", func(h *assets.Asset, _ *assets.Package) { h.Facts.Version = "8.9" }},
		{"unknown OS", "review", func(h *assets.Asset, _ *assets.Package) { h.Facts.OS = "other" }},
		{"not installed", "na", func(_ *assets.Asset, p *assets.Package) { p.Name = "other" }},
		{"unreachable", "review", func(h *assets.Asset, _ *assets.Package) { h.SSH = "unreachable" }},
		{"stale", "review", func(h *assets.Asset, _ *assets.Package) { h.PackageTime = &old }},
		{"missing", "review", func(h *assets.Asset, _ *assets.Package) { h.State = "missing" }},
		{"old active kernel", "reboot", func(h *assets.Asset, p *assets.Package) { p.Name = "kernel-core"; h.Facts.Kernel = "2-9.el9.x86_64" }},
		{"old installed kernel", "fixed", func(h *assets.Asset, p *assets.Package) { p.Name = "kernel-core"; h.Facts.Kernel = "2-10.el9.x86_64" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := assets.Asset{Host: bcc.Host{Status: "Running"}, State: "current", SSH: "reachable",
				Inspected: &now, PackageTime: &now, PackageTask: 3, PackageCount: 1, Facts: &assets.Facts{OS: "Rocky", Version: "9.4", Arch: "x86_64"}}
			pkg := assets.Package{Name: "example", Arch: "x86_64", Version: "1:2-9.el9", Vendor: "Rocky Linux"}
			if tc.change != nil {
				tc.change(&h, &pkg)
			}
			store := testEvidence{packages: []assets.Package{pkg}}
			name := "example"
			if pkg.Name == "kernel-core" {
				name = pkg.Name
				pkg.Version = "1:2-10.el9"
				store.packages = append(store.packages, pkg)
				h.PackageCount++
			}
			a := db.RockyAdvisory{Major: 9, Fixes: []db.RockyFix{{Name: name, Arch: "x86_64", Version: "1:2-10.el9"}}}
			got := assess(store, db.Inventory{}, "key", &h, a, indexFixes(a), now)
			assert.Equal(t, tc.want, got.State)
		})
	}
}

func TestProjectReview(t *testing.T) {
	d := sql.InitConfigCreateTestStore()
	p, err := d.CreateProject(db.Project{Name: "Operations"})
	require.NoError(t, err)
	other, err := d.CreateProject(db.Project{Name: "Other"})
	require.NoError(t, err)
	inv, err := d.CreateInventory(db.Inventory{ProjectID: p.ID, Name: "Cloud", Type: db.InventoryBCC, Inventory: `{"accounts":[{"name":"A","region":"bj","key_id":1},{"name":"B","region":"bj","key_id":2}]}`})
	require.NoError(t, err)
	_, err = d.CreateInventory(db.Inventory{ProjectID: p.ID, Name: "Demo", Type: db.InventoryBCC, Inventory: `{"demo":true}`})
	require.NoError(t, err)
	user := 3
	now := time.Now().UTC().Add(-time.Minute)
	task := db.Task{ID: 44, UserID: &user, ProjectID: p.ID}
	host := bcc.Host{Target: bcc.Target{Account: "A", Region: "bj", ID: "id1", Hostname: "web"}, Status: "Running"}
	data := map[string]assets.Observation{"web": {SSH: "reachable", Facts: &assets.Facts{OS: "Rocky", Version: "9.4", Arch: "x86_64"},
		Packages: []assets.Package{{Name: "example", Version: "0:1-1", Arch: "x86_64", Vendor: "Rocky Linux"}}}}
	require.NoError(t, assets.Record(d, inv, task, bcc.Result{Hosts: []bcc.Host{host}, VerifiedAccounts: []bcc.Account{{Name: "A", Region: "bj", KeyID: 1}}}, now, data))
	a := db.RockyAdvisory{Major: 9, Fixes: []db.RockyFix{{Name: "example", Version: "0:2-1", Arch: "x86_64"}}}
	report, err := Review(t.Context(), d, p.ID, a)
	require.NoError(t, err)
	require.Len(t, report.Rows, 1)
	assert.Equal(t, "review", report.Rows[0].State)
	assert.Len(t, report.Missing, 2)
	fleet, raw, err := assets.LoadFleet(d, p.ID)
	require.NoError(t, err)
	save := func(at time.Time, failed string) {
		for _, id := range []string{"1/bj", "2/bj"} {
			part := fleet[id]
			part.Synced = &at
			part.Failed = nil
			if id == failed {
				part.Failed = []string{"failed"}
			}
			fleet[id] = part
		}
		body, e := json.Marshal(fleet)
		require.NoError(t, e)
		raw.Payload = string(body)
		require.NoError(t, d.SaveCloudState(p.ID, "assets", raw, &inv, nil))
		raw.Revision++
	}
	save(now, "2/bj")
	// A second inventory with another display name and an all-accounts
	// inventory must not suppress a matching host or count it twice.
	for name, config := range map[string]string{
		"single":  `{"accounts":[{"name":"alias","region":"bj","key_id":1}]}`,
		"all":     `{"accounts":[{"name":"A","region":"bj","key_id":1},{"name":"B","region":"bj","key_id":2}]}`,
		"dynamic": `{"all_accounts":true}`,
	} {
		_, err = d.CreateInventory(db.Inventory{ProjectID: p.ID, Name: name, Type: db.InventoryBCC, Inventory: config})
		require.NoError(t, err)
	}
	report, err = Review(t.Context(), d, p.ID, a)
	require.NoError(t, err)
	assert.Equal(t, 2, report.Sources)
	require.Len(t, report.Rows, 1)
	assert.Equal(t, "below", report.Rows[0].State)
	assert.Equal(t, []string{"Cloud / B / bj"}, report.Missing)
	a.ID, a.Severity, a.CVEs = "RLSA-2025:0001", "important", []string{"CVE-2025-1234", "CVE-2025-1235"}
	fixed := a
	fixed.ID = "RLSA-2025:0002"
	fixed.Fixes = []db.RockyFix{{Name: "example", Version: "0:1-1", Arch: "x86_64"}}
	wrongOS := a
	wrongOS.Major = 8
	incomplete := a
	incomplete.ID, incomplete.Incomplete = "RLSA-2025:0003", true
	feed, err := d.GetRockyFeed()
	require.NoError(t, err)
	require.NoError(t, d.SaveRockyFeed(feed, []db.RockyAdvisory{a, fixed, wrongOS, incomplete}))
	result, err := Impact(t.Context(), d, p.ID)
	require.NoError(t, err)
	require.Len(t, result.Groups, 1)
	assert.Equal(t, a.CVEs, result.Groups[0].CVEs)
	assert.Equal(t, 1, result.Skipped)
	assert.Equal(t, report.Missing, result.Missing)
	require.Len(t, result.Groups[0].Patches, 1)
	patch := result.Groups[0].Patches[0]
	assert.Equal(t, "0:1-1", patch.Installed)
	assert.Equal(t, "0:2-1", patch.Fixed)
	assert.Equal(t, []int{0}, patch.Hosts)
	assert.Equal(t, "web", result.Rows[0].Hostname)
	result, err = Impact(t.Context(), d, other.ID)
	require.NoError(t, err)
	assert.Empty(t, result.Rows)
	assert.Empty(t, result.Groups)
	for _, syncAt := range []time.Time{now, now.Add(time.Hour), now.Add(-25 * time.Hour)} {
		failed := ""
		if syncAt.Equal(now) {
			failed = "1/bj"
		}
		save(syncAt, failed)
		report, err = Review(t.Context(), d, p.ID, a)
		require.NoError(t, err)
		require.Len(t, report.Rows, 1)
		assert.Equal(t, "review", report.Rows[0].State)
		assert.Equal(t, "staleCloud", report.Rows[0].Reason)
		assert.Empty(t, report.Rows[0].Evidence)
		result, err = Impact(t.Context(), d, p.ID)
		require.NoError(t, err)
		assert.Empty(t, result.Groups)
		assert.Equal(t, "staleCloud", result.Rows[0].Reason)
	}
	report, err = Review(t.Context(), d, other.ID, a)
	require.NoError(t, err)
	assert.Empty(t, report.Rows)
}

func TestKernelRebootIsNotAnotherMissingUpdate(t *testing.T) {
	pkg := func(name, version string) assets.Package {
		return assets.Package{Name: name, Arch: "x86_64", Version: version, Vendor: "Rocky Linux"}
	}
	row := assessPackages(Host{Kernel: "1-1.x86_64"}, []assets.Package{
		pkg("kernel-core", "0:1-1"), pkg("kernel-core", "0:2-1"), pkg("example", "0:1-1"),
	}, fixIndex{"kernel-core/x86_64": {Version: "0:2-1"}, "example/x86_64": {Version: "0:2-1"}})
	assert.Equal(t, "below", row.State)
	require.Len(t, row.Evidence, 3)
	assert.Equal(t, "reboot", row.Evidence[0].State)
	assert.Equal(t, "below", row.Evidence[2].State)
}
