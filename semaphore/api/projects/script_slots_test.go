package projects

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestScriptSlots(t *testing.T) {
	slots, ok := scriptSlots("500,1,2")
	require.True(t, ok)
	assert.Equal(t, []int{500, 1, 2}, slots)
	for _, v := range []string{"0", "1,1", "-1", "501", "a", "1,"} {
		_, ok = scriptSlots(v)
		assert.False(t, ok)
	}
}
