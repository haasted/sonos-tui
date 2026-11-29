package dots_test

import (
	"testing"

	"charm.land/lipgloss/v2"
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

// Case: each dot styled on its own. Every dot is drawn with the style given
// for its index, and the current one is still filled.
func TestRenderEach_StylesEachDot(t *testing.T) {
	bold := lipgloss.NewStyle().Bold(true)
	var asked []int
	got := dots.RenderEach(2, 3, func(i int) lipgloss.Style {
		asked = append(asked, i)
		if i == 0 {
			return bold
		}
		return lipgloss.NewStyle()
	})

	assert.Equal(t, []int{0, 1, 2}, asked)
	assert.Equal(t, bold.Render("○")+" ○ ●", got)
}

// Case: one page, or none. RenderEach draws nothing and asks for no style.
func TestRenderEach_NothingToPage(t *testing.T) {
	called := false
	style := func(int) lipgloss.Style { called = true; return lipgloss.NewStyle() }

	assert.Empty(t, dots.RenderEach(0, 1, style))
	assert.False(t, called)
}
