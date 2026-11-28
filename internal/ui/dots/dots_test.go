package dots_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/haasted/sonos-tui/internal/ui/dots"
)

// Case: the second of four pages. Four dots, the second filled.
func TestRender_FillsTheCurrentPage(t *testing.T) {
	assert.Equal(t, "○ ● ○ ○", dots.Render(1, 4, dots.Styles{}))
}

// Case: one page, or none. There is nothing to page through, so no dots.
func TestRender_NothingToPage(t *testing.T) {
	assert.Empty(t, dots.Render(0, 1, dots.Styles{}))
	assert.Empty(t, dots.Render(0, 0, dots.Styles{}))
}
