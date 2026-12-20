package rocky

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCompare(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want int
	}{
		{"1:1.0-1", "0:10.0-3", 1}, {"1.0-1.el9_10", "1.0-1.el9_9", 1},
		{"0:1.010-2", "0:1.10-2", 0}, {"1.0~rc1-1", "1.0-1", -1},
		{"1.0^git1-1", "1.0-1", 1}, {"1.0^git1-1", "1.0.1-1", -1},
		{"1a-1", "1.2-1", -1}, {"2-1", "2-1.el9", -1}, {"1:2.1-11", "1:2.1-2", 1},
	} {
		t.Run(tc.a, func(t *testing.T) {
			n, ok := compare(tc.a, tc.b)
			require.True(t, ok)
			assert.Equal(t, tc.want, n)
			n, ok = compare(tc.b, tc.a)
			require.True(t, ok)
			assert.Equal(t, -tc.want, n)
		})
	}
	_, ok := compare("1:4", "2:1-1")
	assert.False(t, ok)
}
