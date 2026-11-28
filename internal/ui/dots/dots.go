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
	if pages < 2 {
		return ""
	}
	dots := make([]string, pages)
	for i := range dots {
		if i == page {
			dots[i] = s.Current.Render(currentGlyph)
		} else {
			dots[i] = s.Other.Render(otherGlyph)
		}
	}
	return strings.Join(dots, " ")
}
