package rocky

import (
	"strconv"
	"strings"

	"github.com/semaphoreui/semaphore/db"
)

func parseRPM(name string) (p db.RockyFix, ok bool) {
	raw := strings.TrimSuffix(name, ".rpm")
	dot := strings.LastIndexByte(raw, '.')
	if dot <= 0 || dot == len(raw)-1 {
		return
	}
	p.Arch = raw[dot+1:]
	raw = raw[:dot]
	release := strings.LastIndexByte(raw, '-')
	if release <= 0 {
		return
	}
	version := strings.LastIndexByte(raw[:release], '-')
	if version <= 0 {
		return
	}
	p.Name, p.Version = raw[:version], raw[version+1:]
	if !strings.Contains(p.Version, ":") {
		p.Version = "0:" + p.Version
	}
	_, _, _, ok = evr(p.Version)
	return
}

func evr(s string) (int, string, string, bool) {
	e, vr, ok := strings.Cut(s, ":")
	if !ok {
		e, vr = "0", s
	}
	if e == "None" || e == "(none)" {
		e = "0"
	}
	epoch, err := strconv.Atoi(e)
	version, release, ok := strings.Cut(vr, "-")
	return epoch, version, release, err == nil && epoch >= 0 && ok && version != "" && release != "" && !strings.Contains(release, "-") && !strings.ContainsAny(vr, " \t\n:/\\")
}

// RPM compares epoch, version, release in that order. A numeric run outranks
// a letter run. Tilde sorts before the base, caret after the base but before
// its next regular segment (rpmvercmp).
func compare(a, b string) (int, bool) {
	ea, va, ra, oka := evr(a)
	eb, vb, rb, okb := evr(b)
	if !oka || !okb {
		return 0, false
	}
	if ea < eb {
		return -1, true
	}
	if ea > eb {
		return 1, true
	}
	if v := segments(va, vb); v != 0 {
		return v, true
	}
	return segments(ra, rb), true
}

func segments(a, b string) int {
	digit := func(c byte) bool { return c >= '0' && c <= '9' }
	alpha := func(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
	trim := func(s string) string {
		for len(s) > 0 && !digit(s[0]) && !alpha(s[0]) && s[0] != '~' && s[0] != '^' {
			s = s[1:]
		}
		return s
	}
	for {
		a, b = trim(a), trim(b)
		if strings.HasPrefix(a, "~") || strings.HasPrefix(b, "~") {
			if !strings.HasPrefix(a, "~") {
				return 1
			}
			if !strings.HasPrefix(b, "~") {
				return -1
			}
			a, b = a[1:], b[1:]
			continue
		}
		if a == "" || b == "" {
			return strings.Compare(a, b)
		}
		if a[0] == '^' || b[0] == '^' {
			if a[0] != '^' {
				return 1
			}
			if b[0] != '^' {
				return -1
			}
			a, b = a[1:], b[1:]
			continue
		}
		numeric := digit(a[0])
		if numeric && !digit(b[0]) {
			return 1
		}
		if !numeric && digit(b[0]) {
			return -1
		}
		match := alpha
		if numeric {
			match = digit
		}
		i, j := 0, 0
		for i < len(a) && match(a[i]) {
			i++
		}
		for j < len(b) && match(b[j]) {
			j++
		}
		x, y := a[:i], b[:j]
		if numeric {
			x, y = strings.TrimLeft(x, "0"), strings.TrimLeft(y, "0")
			if len(x) < len(y) {
				return -1
			}
			if len(x) > len(y) {
				return 1
			}
		}
		if n := strings.Compare(x, y); n != 0 {
			return n
		}
		a, b = a[i:], b[j:]
	}
}
