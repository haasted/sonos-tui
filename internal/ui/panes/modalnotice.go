package panes

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// hintDelay is longer than the player's hint: the reader has just opened
// something and is reading it, not looking at a screen already taken in.
const hintDelay = 5 * time.Second

type (
	// HintDueMsg says a modal has been open hintDelay with no key pressed.
	// BorderTickMsg is one frame of a notice in its bottom border. Gen names
	// the chain, so a modal ignores the messages of every other chain.
	HintDueMsg    struct{ Gen int }
	BorderTickMsg struct{ Gen int }
)

// HintHolder is modal content that sometimes holds the hint back, such as a
// list with no rows yet for the hinted keys to act on. Content that does not
// implement it lets the hint show when it is due.
type HintHolder interface {
	HoldsHint() bool
}

// Notify sets a notice into the modal's bottom border, drawn exactly as Tabs
// draws one into its divider, in place of whatever is there. The notice takes
// over the border's chain, and the command draws its frames.
func (m Modal) Notify(msg NoticeMsg) (Modal, tea.Cmd) {
	m.chain = NextGen()
	m.notice = newNotice(msg, m.borderColor())
	return m, borderTick(m.chain, m.NoticeInterval())
}

// NoticeShowing reports whether any of the notice is still on the border.
func (m Modal) NoticeShowing() bool { return !m.notice.done() }

// NoticeInterval is how often the notice needs repainting while it shows.
func (m Modal) NoticeInterval() time.Duration { return m.notice.interval() }

// BorderGen is the generation of the chain that drives the bottom border:
// the wait for the hint, then a notice's frames. It is 0 when none runs.
func (m Modal) BorderGen() int { return m.chain }

// RetireHint cancels a hint that still waits, because the reader did
// something. A notice already on the border plays out. Update calls it for a
// key; the caller calls it for other input, such as a click.
func (m Modal) RetireHint() Modal {
	if !m.NoticeShowing() {
		m.chain = 0
	}
	return m
}

// startHint begins the wait for the hint, abandoning any running chain. A
// modal with no Hint has no chain.
func (m Modal) startHint() (Modal, tea.Cmd) {
	m.chain = 0
	if m.Hint == "" {
		return m, nil
	}
	m.chain = NextGen()
	gen := m.chain
	return m, tea.Tick(hintDelay, func(time.Time) tea.Msg { return HintDueMsg{Gen: gen} })
}

// hintDue blooms the hint into the border, unless a key or a notice has come
// since, or the content holds it back. A hint held back does not come later.
func (m Modal) hintDue(gen int) (Modal, tea.Cmd) {
	if gen == 0 || gen != m.chain {
		return m, nil
	}
	if holder, ok := m.Content.(HintHolder); ok && holder.HoldsHint() {
		return m, nil
	}
	m.notice = newNotice(NoticeMsg{Level: NoticeInfo, Text: m.Hint, Entrance: NoticeBloom}, m.borderColor())
	return m, borderTick(gen, m.NoticeInterval())
}

// noticeTicked repaints a notice of this chain until it has left the border.
func (m Modal) noticeTicked(gen int) tea.Cmd {
	if gen == 0 || gen != m.chain || !m.NoticeShowing() {
		return nil
	}
	return borderTick(gen, m.NoticeInterval())
}

func borderTick(gen int, every time.Duration) tea.Cmd {
	return tea.Tick(every, func(time.Time) tea.Msg { return BorderTickMsg{Gen: gen} })
}

// noticed draws the box with the notice in its bottom border. The notice owns
// that edge while it lasts, as one owns the divider: the opening light is not
// drawn, and a bump still answers on the top edge.
func (m Modal) noticed(body string, width, height int) string {
	lines := strings.Split(m.frameStyle().Width(width).Height(height).Render(body), "\n")
	drawn := lipgloss.Width(lines[0])
	if m.Light != nil {
		lines[0] = m.edge(ModalTop, drawn)
		m.sides(lines)
	}

	border := lipgloss.RoundedBorder()
	run := strings.Repeat(border.Bottom, max(drawn-2, 0))
	lines[len(lines)-1] = m.borderStyle().Render(border.BottomLeft) +
		m.notice.render(run) + m.borderStyle().Render(border.BottomRight)
	return strings.Join(lines, "\n")
}
