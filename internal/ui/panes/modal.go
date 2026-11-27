package panes

import (
	"image/color"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/haasted/sonos-tui/internal/ui/theme"
)

// ModalMode is how an open modal occupies the screen. Both are supported
// because they suit different content, and because the choice costs nothing:
// the alternate screen is a per-frame property in Bubbletea v2.
type ModalMode int

const (
	// ModalHover composites a sized box over the caller's own frame, claiming
	// no alternate screen. It keeps the surrounding UI visible, but grows the
	// inline frame, which pushes terminal scrollback up.
	ModalHover ModalMode = iota

	// ModalFixed is a hovering modal that takes its whole allowance and sits
	// at the top, rather than fitting itself to its content and floating in
	// the middle. For content that changes while the reader is working in it:
	// a box that resizes and re-centres under a keypress is one they cannot
	// aim at.
	ModalFixed

	// ModalFullScreen fills the terminal via the alternate screen. Unlimited
	// height and no scroll cost, at the price of blanking the screen.
	ModalFullScreen
)

// A hovering modal is allowed the terminal less a margin, then clamped, and
// shrinks to its content below that. The margin keeps it off the very edge;
// the maxima stop it sprawling on a large display. The upper bounds matter for
// more than looks: a frame taller than the terminal has its top lines dropped
// by the renderer, silently cutting off the modal's own first row.
const (
	modalMarginX   = 4
	modalMarginY   = 2
	modalMinWidth  = 34
	modalMaxWidth  = 76
	modalMinHeight = 8
	modalMaxHeight = 26

	modalFrameWidth  = 4 // the border's two columns plus one of padding each side
	modalFrameHeight = 2 // the border's two rows; Padding is horizontal only
)

// ModalEdge names one of the horizontal borders of the box.
type ModalEdge int

const (
	ModalTop ModalEdge = iota
	ModalBottom
	ModalLeft
	ModalRight
)

// BorderCell is how one rune of a lit border is drawn. The zero value leaves
// the rune exactly as the resting border draws it.
type BorderCell struct {
	// Color, when set, replaces the border's resting colour.
	Color color.Color

	// Heavy swaps the rune for the thicker glyph of its own box-drawing
	// family. A terminal cannot draw a thicker line, so weight is the only
	// way a border can look raised rather than merely recoloured.
	Heavy bool
}

// BorderLight draws the runes of the top and bottom borders. It is called for
// each rune with the edge that rune sits on, and how far the rune sits from the
// centre of that edge — 0 in the middle, 1 at a corner.
//
// The modal offers the geometry and knows which glyphs its border owns. What
// the light means, and when it runs, belong to the caller.
type BorderLight func(edge ModalEdge, fromCentre float32) BorderCell

// EscClaimer is modal content that sometimes wants esc for itself, having
// something of its own to close before the modal closes. Content that does
// not implement it lets esc close the modal, as it always has.
type EscClaimer interface {
	ClaimsEsc() bool
}

// Modal is an overlay drawn on top of another view. It owns only its own
// framing, sizing and dismissal; what it contains, when it opens, and what the
// caller does underneath are all the caller's business.
type Modal struct {
	Content tea.Model // rendered inside the box; nil renders an empty modal
	Mode    ModalMode
	Light   BorderLight // nil leaves the border in one resting colour
	Color   color.Color // the border's resting colour; nil keeps the default
	Hint    string      // blooms into the bottom border after a wait; empty shows none

	// sweep and sweptAt are the light that runs once round the border as the
	// modal opens: where it began, which way it goes, and when. Zero sweptAt
	// is a modal that has never been opened, whose border is simply resting.
	sweep   sweepCorner
	sweptAt time.Time

	notice notice // set into the bottom border; the zero value shows nothing
	chain  int    // the generation of the bottom border's chain; 0 when none runs

	open   bool
	width  int // terminal width, not the box's
	height int
}

func NewModal(content tea.Model) Modal {
	return Modal{Content: content}
}

func (m Modal) IsOpen() bool { return m.open }

// Open shows the modal, and the command waits for its Hint. It does NOT send
// the light round: when a light runs is the caller's business, and one that
// fired on every open would be a thing the reader learns to expect.
func (m Modal) Open() (Modal, tea.Cmd) {
	m.open = true
	m.sweep, m.sweptAt = sweepCorner{}, time.Time{}
	m.notice = notice{}
	return m.startHint()
}

// Close hides the modal and ends the chain of its bottom border.
func (m Modal) Close() Modal {
	m.open = false
	m.chain = 0
	return m
}

func (m Modal) Toggle() Modal {
	if m.open {
		return m.Close()
	}
	m.open = true
	return m
}

// SetSize records the terminal's dimensions, which the modal sizes itself
// against. Callers should feed it every tea.WindowSizeMsg.
func (m Modal) SetSize(width, height int) Modal {
	m.width, m.height = width, height
	return m
}

// AltScreen reports whether the caller should set View.AltScreen this frame.
// Modal deliberately does not build the view itself: that would tie a reusable
// component to one program's rendering lifecycle.
func (m Modal) AltScreen() bool {
	return m.open && m.Mode == ModalFullScreen
}

// BoxSize is the modal's outer size, border included. A hovering modal shrinks
// to fit its content rather than always taking its full allowance: a short
// modal in a tall box wastes space, and in hover mode every row it does not
// need is a row of inline frame growth avoided.
func (m Modal) BoxSize() (width, height int) {
	if m.Mode == ModalFullScreen {
		return m.width, m.height
	}
	if m.Mode == ModalFixed {
		return m.allowance() // the whole allowance, whatever the content is
	}

	allowedWidth, allowedHeight := m.allowance()
	wanted, wantedHeight := m.contentSize()

	return clamp(wanted, min(modalMinWidth, allowedWidth), allowedWidth),
		clamp(wantedHeight, min(modalMinHeight, allowedHeight), allowedHeight)
}

// allowance is the largest a hovering modal may be: a share of the terminal,
// clamped, and never larger than the terminal itself. The terminal wins over
// the minimum, because the renderer answers an oversized frame by dropping its
// top lines rather than by complaining.
func (m Modal) allowance() (width, height int) {
	return min(clamp(m.width-modalMarginX, modalMinWidth, modalMaxWidth), m.width),
		min(clamp(m.height-modalMarginY, modalMinHeight, modalMaxHeight), m.height)
}

// ContentRows is the most rows of content the modal will show. Content that
// scrolls needs this: the modal clips whatever goes past it, so a list has to
// know how much of itself to draw.
func (m Modal) ContentRows() int {
	if m.Mode == ModalFullScreen {
		return max(m.height-modalFrameHeight, 0)
	}
	_, allowed := m.allowance()
	return max(allowed-modalFrameHeight, 0)
}

// ContentColumns is the widest the modal will draw content, for content that
// lays out its own columns. It is an upper bound, not a demand: a modal still
// shrinks to what its content actually renders.
func (m Modal) ContentColumns() int {
	if m.Mode == ModalFullScreen {
		return max(m.width-modalFrameWidth, 0)
	}
	allowed, _ := m.allowance()
	return max(allowed-modalFrameWidth, 0)
}

// contentSize is the outer size the content would like, its frame included.
func (m Modal) contentSize() (width, height int) {
	if m.Content == nil {
		return 0, 0
	}
	body := m.Content.View().Content
	return lipgloss.Width(body) + modalFrameWidth, lipgloss.Height(body) + modalFrameHeight
}

// Update dismisses the modal on esc, runs its border's chain and forwards
// everything else to its content. Callers must stop routing messages elsewhere
// while IsOpen: an open modal owns the keyboard.
func (m Modal) Update(msg tea.Msg) (Modal, tea.Cmd) {
	if !m.open {
		return m, nil
	}
	switch msg := msg.(type) {
	case HintDueMsg:
		return m.hintDue(msg.Gen)
	case BorderTickMsg:
		return m, m.noticeTicked(msg.Gen)
	case tea.KeyMsg:
		m = m.RetireHint()
	}

	// esc closes the modal, unless its content has a mode of its own to
	// unwind first -- a filter box, say. The content is asked rather than
	// named here, so Modal stays ignorant of what it is holding.
	if key, ok := msg.(tea.KeyMsg); ok && key.String() == "esc" {
		claimer, claims := m.Content.(EscClaimer)
		if !claims || !claimer.ClaimsEsc() {
			return m.Close(), nil
		}
	}
	if m.Content == nil {
		return m, nil
	}

	content, cmd := m.Content.Update(msg)
	m.Content = content
	return m, cmd
}

// ViewOver composites the modal onto the view behind it, where origin puts it.
//
// The two modes differ in what "behind" means. ModalFullScreen draws onto the
// alternate screen, which starts blank, so background is redrawn here padded to
// the terminal — the caller's inline frame does not show through it.
// ModalHover keeps background at its natural size, so the modal sits within the
// caller's own frame and the surrounding UI stays visible.
func (m Modal) ViewOver(background string) string {
	if !m.open {
		return background
	}

	backdrop := background
	if m.Mode == ModalFullScreen {
		backdrop = lipgloss.NewStyle().Width(m.width).Height(m.height).Render(background)
	}

	box := m.box()
	x, y := m.origin(lipgloss.Width(backdrop), lipgloss.Height(backdrop), lipgloss.Width(box), lipgloss.Height(box))

	return lipgloss.NewCompositor(
		lipgloss.NewLayer(backdrop),
		lipgloss.NewLayer(box).X(x).Y(y).Z(1),
	).Render()
}

// ContentPoint maps a point on the view the modal is drawn over to the same
// point in its content, counted from the content's top-left. It reports false
// for a point outside the content: off the box, on its border or its padding.
func (m Modal) ContentPoint(background string, x, y int) (int, int, bool) {
	if !m.open {
		return 0, 0, false
	}
	backWidth, backHeight := lipgloss.Width(background), lipgloss.Height(background)
	if m.Mode == ModalFullScreen {
		backWidth, backHeight = m.width, m.height
	}
	width, height := m.BoxSize()
	left, top := m.origin(backWidth, backHeight, width, height)

	cx, cy := x-left-modalFrameWidth/2, y-top-modalFrameHeight/2
	if cx < 0 || cy < 0 || cx >= width-modalFrameWidth || cy >= height-modalFrameHeight {
		return 0, 0, false
	}
	return cx, cy, true
}

// origin is where the box's top-left sits on its backdrop: centred, or at the
// top for ModalFixed. Its size does not change with its content, so centring
// it vertically would only move it when the terminal did -- but the top is
// where the reader is already looking.
func (m Modal) origin(backWidth, backHeight, boxWidth, boxHeight int) (x, y int) {
	x = max((backWidth-boxWidth)/2, 0)
	if m.Mode == ModalFixed {
		return x, 0
	}
	return x, max((backHeight-boxHeight)/2, 0)
}

// box renders the border and the content inside it, clipped to the box so
// oversized content cannot push the frame past the terminal.
func (m Modal) box() string {
	width, height := m.BoxSize()

	var body string
	if m.Content != nil {
		body = m.Content.View().Content
	}

	inner := max(height-2, 0) // the border's own two rows, never fewer than none
	if lines := strings.Split(body, "\n"); len(lines) > inner {
		body = strings.Join(lines[:inner], "\n")
	}
	if m.NoticeShowing() {
		return m.noticed(body, width, height)
	}

	// Width counts the border, Height does not — an asymmetry in lipgloss
	// that silently costs two columns if the box is sized as if they matched.
	// The sweep owns all four sides while it runs, so the content is rendered
	// without a border for it to draw around. The bump only ever wanted the
	// two horizontal ones, and keeps lipgloss's own border underneath.
	// A bump answers a keypress and the sweep only announces the box, so a
	// reader who presses against an edge during the opening light sees their
	// own answer. Light is nil whenever nothing is bumping, so the sweep has
	// the border back as soon as the pulse cools.
	if m.sweeping() && m.Light == nil {
		// inner rows inside a border of its own: height in total, the same as
		// the resting box below, so the modal keeps its size as the light ends.
		content := modalInnerStyle.Width(width - 2).Height(inner).Render(body)
		return m.sweptBorder(content, width, inner)
	}

	// height, not inner: lipgloss counts a border in a bordered style's
	// Height, so asking for inner drew short content two rows shorter.
	box := m.frameStyle().Width(width).Height(height).Render(body)
	if m.Light == nil {
		return box
	}
	return m.lit(box)
}

// lit replaces all four borders with ones the caller has coloured. The rows
// are rebuilt from the border runes rather than recoloured in place: a
// rendered line carries its own escapes, and parsing those back out would be
// guesswork about how lipgloss chose to write them.
func (m Modal) lit(box string) string {
	lines := strings.Split(box, "\n")
	if len(lines) < 2 {
		return box
	}

	width := lipgloss.Width(box)
	lines[0] = m.edge(ModalTop, width)
	lines[len(lines)-1] = m.edge(ModalBottom, width)
	m.sides(lines)
	return strings.Join(lines, "\n")
}

// sides redraws the vertical border on every line between the top and the
// bottom, asking the caller for each rune's colour as edge does. The content
// between the two runes is kept as it was drawn, escapes and all.
func (m Modal) sides(lines []string) {
	rows := len(lines) - 2
	if rows <= 0 {
		return
	}
	centre := float32(rows-1) / 2
	vertical := lipgloss.RoundedBorder().Left
	for i := 1; i <= rows; i++ {
		width := ansi.StringWidth(lines[i])
		if width < 2 {
			continue
		}
		fromCentre := abs32(float32(i-1)-centre) / max(centre, 1)
		lines[i] = m.sideRune(ModalLeft, vertical, fromCentre) +
			ansi.Cut(lines[i], 1, width-1) +
			m.sideRune(ModalRight, vertical, fromCentre)
	}
}

// sideRune draws one rune of a vertical border, lit or at rest.
func (m Modal) sideRune(which ModalEdge, glyph string, fromCentre float32) string {
	cell := m.Light(which, fromCentre)
	if cell.Heavy {
		glyph = string(heavy([]rune(glyph)[0]))
	}
	style := m.borderStyle()
	if cell.Color != nil {
		style = lipgloss.NewStyle().Foreground(cell.Color)
	}
	return style.Render(glyph)
}

// edge draws one horizontal border, asking the caller for each rune's colour.
func (m Modal) edge(which ModalEdge, width int) string {
	border := lipgloss.RoundedBorder()
	left, fill, right := border.TopLeft, border.Top, border.TopRight
	if which == ModalBottom {
		left, fill, right = border.BottomLeft, border.Bottom, border.BottomRight
	}

	runes := []rune(left + strings.Repeat(fill, max(width-2, 0)) + right)
	centre := float32(len(runes)-1) / 2

	var b strings.Builder
	for i, r := range runes {
		cell := m.Light(which, abs32(float32(i)-centre)/max(centre, 1))

		if cell.Heavy {
			r = heavy(r)
		}
		style := m.borderStyle()
		if cell.Color != nil {
			style = lipgloss.NewStyle().Foreground(cell.Color)
		}
		b.WriteString(style.Render(string(r)))
	}
	return b.String()
}

// heavy is the thicker glyph of a box-drawing rune's own family, and the rune
// itself when it has none. The rounded corners have no heavy form of their own,
// so they square off — which reads as the corner taking the weight rather than
// as a different border.
func heavy(r rune) rune {
	switch r {
	case '─':
		return '━'
	case '│':
		return '┃'
	case '╭', '┌':
		return '┏'
	case '╮', '┐':
		return '┓'
	case '╰', '└':
		return '┗'
	case '╯', '┘':
		return '┛'
	default:
		return r
	}
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func clamp(v, lo, hi int) int { return min(max(v, lo), hi) }

// modalInnerStyle is modalStyle without its border, for the sweep to draw its
// own around. The padding and the sizing must match, or the box would change
// shape as the light finished.
var modalInnerStyle = lipgloss.NewStyle().Padding(0, 1)

var modalStyle = lipgloss.NewStyle().
	Border(lipgloss.RoundedBorder()).
	Padding(0, 1)

func modalBorderColor() color.Color {
	return theme.LightDark(lipgloss.Color("#B45309"), lipgloss.Color("#FBBF24"))
}

// borderColor is the colour the border rests at.
func (m Modal) borderColor() color.Color {
	if m.Color != nil {
		return m.Color
	}
	return modalBorderColor()
}

func (m Modal) borderStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(m.borderColor())
}

// frameStyle is the whole box, drawn in this modal's border colour.
func (m Modal) frameStyle() lipgloss.Style {
	return modalStyle.BorderForeground(m.borderColor())
}
