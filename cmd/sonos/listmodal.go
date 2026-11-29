// How the application drives a list modal, whichever list it holds: the
// repaint chain behind its arrows and pulses, the wheel, and its size.
// listview.go holds the list itself; panes.Modal holds the key hint.
package main

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/haasted/sonos-tui/internal/ui/panes"
)

// listContent is what a list modal holds, and what the application needs
// from it without knowing which list it is.
type listContent interface {
	tea.Model
	animating() bool // something on screen moves, so it needs frames
	bumping() bool   // an end is lit, which a fresh chain must carry
	panes.HintHolder // no rows yet for the hinted keys to act on
	borderLight() panes.BorderLight
	typing() bool // the filter box is open, so a key is text
	resized(rows, width int) tea.Model
}

// listSlot is one list modal and the repaint chain behind its arrows and
// pulses. The pointers reach into the appModel the slot was taken from, so a
// method takes its slots from its own receiver, never from a caller.
type listSlot struct {
	modal *panes.Modal
	pulse *int
	help  helpTable // what "?" shows over it
}

// listTickMsg is one frame of a list's repaint chain. Generations are unique
// across the process, so the generation alone says which list it is for.
type listTickMsg struct{ gen int }

// listClickMsg is a click on a line of a list modal's content, counted from
// the top of its heading, and when it came.
type listClickMsg struct {
	line int
	at   time.Time
}

func listTick(gen int) tea.Cmd {
	return tea.Tick(listPulseInterval, func(time.Time) tea.Msg { return listTickMsg{gen: gen} })
}

// listSlots are every list modal, in the order they are drawn.
func (m *appModel) listSlots() []listSlot {
	return []listSlot{m.queueSlot(), m.favouritesSlot(), m.searchSlot()}
}

func (m *appModel) queueSlot() listSlot {
	return listSlot{modal: &m.queue, pulse: &m.queueGen, help: queueHelp}
}

func (m *appModel) favouritesSlot() listSlot {
	return listSlot{modal: &m.favourites, pulse: &m.favouritesGen, help: favouritesHelp}
}

func (m *appModel) searchSlot() listSlot {
	return listSlot{modal: &m.search, pulse: &m.searchGen, help: searchHelp}
}

// listSweeping reports whether the opening light is still going round any
// list modal.
func (m *appModel) listSweeping() bool {
	for _, slot := range m.listSlots() {
		if slot.modal.Sweeping() {
			return true
		}
	}
	return false
}

// openList is the list modal that is open, if any.
func (m *appModel) openList() (listSlot, bool) {
	for _, slot := range m.listSlots() {
		if slot.modal.IsOpen() {
			return slot, true
		}
	}
	return listSlot{}, false
}

// updateList hands a key to the open list modal. It takes the keyboard while
// open, arrow keys included: up and down scroll the list, not the volume.
func (m appModel) updateList(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	slot, ok := m.openList()
	if !ok {
		return m, nil
	}
	*slot.modal = slot.modal.RetireHint()
	if msg.String() == "?" && !m.listTyping() {
		help := slot.help
		if s, ok := slot.modal.Content.(searchContent); ok && s.inPage && s.showsPage() {
			help = browsePageHelp // the page has the keys, not the results
		}
		return m.openHelp(help)
	}

	modal, cmd := slot.modal.Update(msg)
	*slot.modal = modal
	if !modal.IsOpen() {
		*slot.pulse = panes.NextGen() // the chain dies with the list
		return m, cmd
	}
	if content, ok := modal.Content.(listContent); ok && content.bumping() {
		return m, tea.Batch(cmd, restartListChain(slot))
	}
	return m, cmd
}

// listTyping reports that the open list's filter box gets the next key as
// text: the box is open and nothing hides the list.
func (m appModel) listTyping() bool {
	slot, open := m.openList()
	if !open || !m.fits() || m.help.IsOpen() || m.marking.IsOpen() || m.grouping.IsOpen() {
		return false
	}
	content, ok := slot.modal.Content.(listContent)
	return ok && content.typing()
}

// applyListWheel hands a wheel notch to the open list, the way the arrow keys
// are handed to it, while the list is what the reader is looking at.
func (m appModel) applyListWheel(msg tea.MouseWheelMsg) (tea.Model, tea.Cmd) {
	slot, ok := m.openList()
	if !ok || !m.listTakesTheWheel() {
		return m, nil
	}
	*slot.modal = slot.modal.RetireHint()

	modal, cmd := slot.modal.Update(msg)
	*slot.modal = modal
	if content, ok := modal.Content.(listContent); ok && content.bumping() {
		return m, tea.Batch(cmd, restartListChain(slot))
	}
	return m, cmd
}

// applyListClick hands a click to the open list, translated from the
// terminal's rows to the list's lines. Off the list's content it does nothing.
func (m appModel) applyListClick(msg tea.MouseClickMsg) (tea.Model, tea.Cmd) {
	slot, ok := m.openList()
	if !ok || !m.listTakesTheWheel() || m.marking.IsOpen() || msg.Button != tea.MouseLeft {
		return m, nil
	}
	_, line, inside := slot.modal.ContentPoint(m.backdrop(), msg.X, msg.Y-m.screenTop)
	if !inside {
		return m, nil
	}
	*slot.modal = slot.modal.RetireHint()

	modal, cmd := slot.modal.Update(listClickMsg{line: line, at: time.Now()})
	*slot.modal = modal
	return m, cmd
}

// listTakesTheWheel reports a list as the topmost thing on screen, the only
// time the program asks for the mouse: everywhere else the terminal keeps it,
// and with it the reader's text selection.
func (m appModel) listTakesTheWheel() bool {
	_, open := m.openList()
	return open && !m.help.IsOpen() && !m.signIn.IsOpen() && !m.settings.IsOpen() && m.fits()
}

// restartListChain begins a fresh repaint chain and abandons any running one.
// A bump on a list that fits has no chain to ride, and taking a generation
// each time is what keeps exactly one of them alive.
func restartListChain(slot listSlot) tea.Cmd {
	*slot.pulse = panes.NextGen()
	return listTick(*slot.pulse)
}

// applyListTick repaints a list. It re-arms only while the same modal is open
// and something on it still moves, so the chain cannot outlive either.
func (m appModel) applyListTick(msg listTickMsg) (tea.Model, tea.Cmd) {
	for _, slot := range m.listSlots() {
		if *slot.pulse != msg.gen || !slot.modal.IsOpen() {
			continue
		}
		if content, ok := slot.modal.Content.(listContent); ok && content.animating() {
			return m, listTick(msg.gen)
		}
	}
	return m, nil
}

// resizeLists sizes every list modal to the terminal and tells each list how
// many rows it may draw. The modal clips anything past that, so a list which
// does not know cannot scroll correctly.
func (m appModel) resizeLists(width, height int) appModel {
	for _, slot := range m.listSlots() {
		*slot.modal = slot.modal.SetSize(width, height)
		if content, ok := slot.modal.Content.(listContent); ok {
			slot.modal.Content = content.resized(slot.modal.ContentRows(), slot.modal.ContentColumns())
		}
	}
	return m
}

// litLists are the list modals as this frame draws them, each border lit by
// its own pulse. The light is read fresh each frame: it depends on when the
// reader last pressed against an end.
func (m appModel) litLists() []panes.Modal {
	var lit []panes.Modal
	for _, slot := range m.listSlots() {
		modal := *slot.modal
		if content, ok := modal.Content.(listContent); ok {
			modal.Light = content.borderLight()
		}
		lit = append(lit, modal)
	}
	return lit
}
