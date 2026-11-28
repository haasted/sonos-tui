package main

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/haasted/sonos-tui/internal/ui/panes"
)

// Case: ? in the grouping modal, which opens the help over it with the
// grouping's own table. The help then takes the keys, not the list.
func TestGroupingHelp_QuestionMarkOpensItOverTheList(t *testing.T) {
	m := pressKey(householdOnScreen(t), "g")
	cursor := groupingOf(t, m).cursor

	m = pressKey(m, "?")
	if !m.help.IsOpen() {
		t.Fatal("? in the grouping modal opened no help")
	}
	if !strings.Contains(plain(m.View().Content), "toggle group membership") {
		t.Fatal("the help shows another table than the grouping's")
	}

	m = pressKey(m, "down")
	if groupingOf(t, m).cursor != cursor {
		t.Fatal("a key went past the help to the list behind it")
	}
}

// Case: closing the help with ? or esc. The grouping modal is still open
// behind it.
func TestGroupingHelp_ClosingLeavesTheListOpen(t *testing.T) {
	for _, key := range []string{"?", "esc"} {
		m := pressKey(pressKey(pressKey(householdOnScreen(t), "g"), "?"), key)

		if m.help.IsOpen() {
			t.Fatalf("%s did not close the help", key)
		}
		if !m.grouping.IsOpen() {
			t.Fatalf("%s closed the grouping modal with the help", key)
		}
	}
}

// Case: the table in the smallest terminal the UI shows in. It must fit one
// column of the help modal, or the popup clips.
func TestGroupingHelp_TheTableFits(t *testing.T) {
	m := sizedModel(t)
	body := helpContent{table: groupingHelp}.View().Content

	if w := lipgloss.Width(body); w > m.help.ContentColumns() {
		t.Fatalf("the table is %d wide, the help shows %d", w, m.help.ContentColumns())
	}
	if h := lipgloss.Height(body); h > m.help.ContentRows() {
		t.Fatalf("the table is %d rows, the help shows %d", h, m.help.ContentRows())
	}
}

// Case: the grouping left open with nothing pressed. Once the wait is up the
// hint goes into the border.
func TestGroupingHint_ShowsAfterTheWait(t *testing.T) {
	m := pressKey(householdOnScreen(t), "g")

	m = deliver(m, panes.HintDueMsg{Gen: m.grouping.BorderGen()})

	if !m.grouping.NoticeShowing() {
		t.Fatal("no hint after the grouping sat open with nothing pressed")
	}
}

// Case: a key before the wait is up, ? included: ? is taken before the
// modal sees it. Either way the hint does not come.
func TestGroupingHint_AKeyCancelsIt(t *testing.T) {
	for _, key := range []string{"down", "?"} {
		m := pressKey(householdOnScreen(t), "g")
		due := panes.HintDueMsg{Gen: m.grouping.BorderGen()}

		m = pressKey(m, key)
		m = deliver(m, due)

		if m.grouping.NoticeShowing() {
			t.Fatalf("the hint showed after %s was pressed", key)
		}
	}
}
