package tasks

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/semaphoreui/semaphore/services/assets"
)

// Accept a complete, private regular file for a verified host. A partial list
// could incorrectly mark unreported packages as absent.
func readRPM(dir, host string) ([]assets.Package, error) {
	path := filepath.Join(dir, fmt.Sprintf("%x.rpm.tsv", sha256.Sum256([]byte(host))))
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	const limit = 4 << 20
	invalid := fmt.Errorf("invalid RPM manifest")
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > limit {
		return nil, invalid
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(data)) != info.Size() || !utf8.Valid(data) {
		return nil, invalid
	}
	var packages []assets.Package
	for _, line := range bytes.Split(bytes.TrimSuffix(data, []byte("\n")), []byte("\n")) {
		fields := strings.Split(string(line), "\t")
		if len(fields) != 4 || fields[0] == "" || fields[1] == "" || fields[2] == "" || len(fields[0]) > 255 ||
			len(fields[1]) > 512 || len(fields[2]) > 64 || len(fields[3]) > 512 ||
			slices.ContainsFunc(fields, func(s string) bool { return strings.IndexFunc(s, unicode.IsControl) >= 0 }) {
			return nil, invalid
		}
		packages = append(packages, assets.Package{Name: fields[0], Version: fields[1], Arch: fields[2], Vendor: fields[3]})
	}
	slices.SortFunc(packages, func(a, b assets.Package) int { return strings.Compare(a.Name, b.Name) })
	return packages, nil
}
