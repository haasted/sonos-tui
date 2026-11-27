package panes_test

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/haasted/sonos-tui/internal/ui/panes"
)

// Case: a modal left open with nothing pressed. The hint blooms into the
// border when due, its frames run while it shows, and stop when it has gone.
func TestModalHint_BloomsAfterTheWaitAndItsFramesEnd(t *testing.T) {
	m, wait := hintModal(panes.StaticContent("body")).Open()
	require.NotNil(t, wait, "no wait for the hint")
	gen := m.BorderGen()
	require.NotZero(t, gen)

	m, frame := m.Update(panes.HintDueMsg{Gen: gen})
	require.NotNil(t, frame, "the hint showed with no frames to draw it")
	assert.True(t, m.NoticeShowing())
	assert.Contains(t, plainNotice(panes.ModalBox(shown(m, bloomed))), hintText)

	_, next := m.Update(panes.BorderTickMsg{Gen: gen})
	assert.NotNil(t, next, "the frames stopped while the hint showed")

	m = panes.SetModalNoticeElapsed(m, time.Minute)
	_, last := m.Update(panes.BorderTickMsg{Gen: gen})
	assert.Nil(t, last, "the frames ran on after the hint had gone")
}

// Case: a key before the hint is due. The reader has found the keys, so the
// hint does not come.
func TestModalHint_AKeyBeforeItCancelsIt(t *testing.T) {
	m := panes.Opened(hintModal(panes.StaticContent("body")))
	due := panes.HintDueMsg{Gen: m.BorderGen()}

	m, _ = m.Update(tea.KeyPressMsg{Code: 'x'})
	m, cmd := m.Update(due)

	assert.Nil(t, cmd)
	assert.False(t, m.NoticeShowing())
	assert.Zero(t, m.BorderGen())
}

// Case: input other than a key, such as a click, that the caller reports.
func TestModalHint_RetireHintCancelsAWait(t *testing.T) {
	m := panes.Opened(hintModal(panes.StaticContent("body")))
	due := panes.HintDueMsg{Gen: m.BorderGen()}

	m, _ = m.RetireHint().Update(due)

	assert.False(t, m.NoticeShowing())
}

// Case: a key while the hint already shows. It plays out rather than stop
// mid-sentence.
func TestModalHint_AKeyAfterItShowsLetsItPlayOut(t *testing.T) {
	m := panes.Opened(hintModal(panes.StaticContent("body")))
	gen := m.BorderGen()
	m, _ = m.Update(panes.HintDueMsg{Gen: gen})

	m, _ = m.Update(tea.KeyPressMsg{Code: 'x'})
	_, next := m.Update(panes.BorderTickMsg{Gen: gen})

	assert.True(t, m.NoticeShowing())
	assert.NotNil(t, next, "a key stopped the frames of a hint that showed")
}

// Case: the modal closed before the hint is due, or while it shows. The
// chain ends with the modal.
func TestModalHint_CloseEndsTheChain(t *testing.T) {
	m := panes.Opened(hintModal(panes.StaticContent("body")))
	gen := m.BorderGen()

	closed := m.Close()
	closed, due := closed.Update(panes.HintDueMsg{Gen: gen})
	assert.Nil(t, due)
	assert.Zero(t, closed.BorderGen())

	m, _ = m.Update(panes.HintDueMsg{Gen: gen})
	_, tick := m.Close().Update(panes.BorderTickMsg{Gen: gen})
	assert.Nil(t, tick, "the frames outlived the modal")

	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.False(t, m.IsOpen())
	assert.Zero(t, m.BorderGen(), "esc left the chain running")
}

// Case: a notice while the hint waits. The notice takes over the border and
// its chain, and the old wait does nothing.
func TestModalHint_ANoticeTakesOverTheChain(t *testing.T) {
	m := panes.Opened(hintModal(panes.StaticContent("body")))
	old := m.BorderGen()

	broke := panes.NoticeMsg{Level: panes.NoticeError, Text: "it broke"}
	m, frame := m.Notify(broke)
	require.NotNil(t, frame)
	assert.NotEqual(t, old, m.BorderGen())

	m, due := m.Update(panes.HintDueMsg{Gen: old})
	assert.Nil(t, due, "the old wait fired over the notice")
	assert.Contains(t, plainNotice(panes.ModalBox(shown(m, broke))), "it broke")

	_, next := m.Update(panes.BorderTickMsg{Gen: m.BorderGen()})
	assert.NotNil(t, next, "the notice has no frames")
}

// Case: messages of another chain, such as another modal's. They do nothing
// and do not reach the content.
func TestModalHint_ForeignGenerationsAreIgnored(t *testing.T) {
	m := panes.Opened(hintModal(countingContent{}))
	foreign := panes.NextGen()

	m, due := m.Update(panes.HintDueMsg{Gen: foreign})
	m, tick := m.Update(panes.BorderTickMsg{Gen: foreign})

	assert.Nil(t, due)
	assert.Nil(t, tick)
	assert.False(t, m.NoticeShowing())
	assert.Equal(t, 0, m.Content.(countingContent).seen, "a chain message reached the content")
}

// Case: content that holds the hint back when it is due, such as an empty
// list. Nothing shows, and the hint does not come later.
func TestModalHint_ContentCanHoldItBack(t *testing.T) {
	m := panes.Opened(hintModal(holdingContent{holds: true}))
	gen := m.BorderGen()

	m, cmd := m.Update(panes.HintDueMsg{Gen: gen})
	assert.Nil(t, cmd)
	assert.False(t, m.NoticeShowing())

	m.Content = holdingContent{}
	m, _ = m.Update(panes.BorderTickMsg{Gen: gen})
	assert.False(t, m.NoticeShowing(), "a held hint came later")

	ready := panes.Opened(hintModal(holdingContent{}))
	ready, _ = ready.Update(panes.HintDueMsg{Gen: ready.BorderGen()})
	assert.True(t, ready.NoticeShowing(), "content that is ready held the hint back")
}

// Case: a modal with no hint. It opens with no wait and no chain.
func TestModalHint_NoHintNoChain(t *testing.T) {
	m, wait := panes.NewModal(panes.StaticContent("body")).SetSize(70, 20).Open()

	assert.Nil(t, wait)
	assert.Zero(t, m.BorderGen())
}

// Case: generations from many calls. Each is new, and none is the 0 that
// stands for no chain.
func TestNextGen_IsUniqueAndNeverZero(t *testing.T) {
	seen := map[int]bool{0: true}
	for range 100 {
		gen := panes.NextGen()
		require.False(t, seen[gen], "generation %d came twice", gen)
		seen[gen] = true
	}
}

const hintText = "enter chooses · esc closes"

var bloomed = panes.NoticeMsg{Level: panes.NoticeInfo, Text: hintText, Entrance: panes.NoticeBloom}

// holdingContent holds the hint back while holds is set.
type holdingContent struct{ holds bool }

var (
	_ tea.Model        = holdingContent{}
	_ panes.HintHolder = holdingContent{}
)

func (c holdingContent) Init() tea.Cmd                       { return nil }
func (c holdingContent) Update(tea.Msg) (tea.Model, tea.Cmd) { return c, nil }
func (c holdingContent) View() tea.View                      { return tea.NewView("list") }
func (c holdingContent) HoldsHint() bool                     { return c.holds }

func hintModal(content tea.Model) panes.Modal {
	m := panes.NewModal(content)
	m.Hint = hintText
	return m.SetSize(70, 20)
}

// shown is the modal with its notice fully open, so the text can be read.
func shown(m panes.Modal, msg panes.NoticeMsg) panes.Modal {
	return panes.SetModalNoticeElapsed(m, panes.NoticeOpenFor(msg)+time.Second)
}
