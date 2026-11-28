// Package dots draws a quiet position indicator for something that pages
// sideways: one dot per page, the current one filled.
package dots

import (
	"strings"

	"charm.land/lipgloss/v2"
)

const (
	currentGlyph = "●"
	otherGlyph   = "○"
)

// Styles colour the current page's dot and the others.
type Styles struct {
	Current lipgloss.Style
	Other   lipgloss.Style
}

// Render draws one dot per page, with page (counted from 0) filled. It is
// empty when there is nothing to page through.
func Render(page, pages int, s Styles) string {
	return RenderEach(page, pages, func(i int) lipgloss.Style {
		if i == page {
			return s.Current
		}
		return s.Other
	})
}

// RenderEach draws the dots as Render does, but style gives each dot its own
// style, so a caller can set one dot apart from the others.
func RenderEach(page, pages int, style func(i int) lipgloss.Style) string {
	if pages < 2 {
		return ""
	}
	dots := make([]string, pages)
	for i := range dots {
		glyph := otherGlyph
		if i == page {
			glyph = currentGlyph
		}
		dots[i] = style(i).Render(glyph)
	}
	return strings.Join(dots, " ")
}
