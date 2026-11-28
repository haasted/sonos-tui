package main

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/stretchr/testify/assert"

	"github.com/haasted/sonos-tui/internal/sonos"
)

// Case: short room names, with one speaker and with three. The list keeps
// its minimum width either way, so the box neither pinches nor grows.
func TestGrouping_ShortNamesKeepTheMinimumWidth(t *testing.T) {
	one := groupingFor("Bad", []sonos.ZoneMember{{ID: "A", RoomName: "Køkken"}}, nil)
	three := groupingFor("Bad", []sonos.ZoneMember{
		{ID: "A", RoomName: "Køkken"}, {ID: "B", RoomName: "Stue"}, {ID: "C", RoomName: "Kontor"},
	}, nil)

	assert.Equal(t, groupMinWidth, widestLine(one.View().Content))
	assert.Equal(t, groupMinWidth, widestLine(three.View().Content))
}

// Case: a short room name and a long one, each with the same short list.
// The box is as wide for both.
func TestGrouping_TheRoomNameDoesNotChangeTheWidth(t *testing.T) {
	members := []sonos.ZoneMember{{ID: "A", RoomName: "Stue"}}

	short := groupingFor("Bad", members, nil)
	long := groupingFor("Soveværelse", members, nil)

	assert.Equal(t, widestLine(short.View().Content), widestLine(long.View().Content))
}

// Case: a room name longer than the minimum. The list grows to fit it.
func TestGrouping_ALongNameWidensTheList(t *testing.T) {
	long := strings.Repeat("x", groupMinWidth+5)
	g := groupingFor("Bad", []sonos.ZoneMember{{ID: "A", RoomName: long}}, nil)

	assert.Greater(t, widestLine(g.View().Content), groupMinWidth)
}

// widestLine is the width of the widest line of s.
func widestLine(s string) int {
	widest := 0
	for line := range strings.SplitSeq(s, "\n") {
		widest = max(widest, lipgloss.Width(line))
	}
	return widest
}
