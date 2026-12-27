// Package sinput wraps charm.land/bubbles/v2/textinput with mouse-driven text
// selection (click-to-position, double-click word, triple-click all, drag).
//
// Usage in a dialog:
//
//  1. Replace `textinput.Model` fields with `sinput.Model`.
//  2. In GetHitRegions, register a 1-row hit region for the input area and
//     call m.input.SetScreenTextX(offsetX + borderCols + promptW) to store
//     the absolute screen X of the first text character.
//  3. In Update, handle LayerHitMsg for the input region by calling
//     m.input.HandleClick(msg.X).
//  4. In Update, forward tea.MouseMotionMsg / tea.MouseReleaseMsg to sinput
//     when m.input.IsSelecting().
package sinput

import (
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/atotto/clipboard"
	"github.com/charmbracelet/x/ansi"

	"DockSTARTer2/internal/clip"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/strutil"
	"DockSTARTer2/internal/tui/components/selection"
)

// ─── Message types for context-menu clipboard operations ────────────────────

// PasteMsg inserts Text at the cursor position, replacing any active selection.
type PasteMsg struct{ Text string }

// CutMsg moves the active selection (or the entire value) to the clipboard.
type CutMsg struct{}

// SelectAllMsg selects all text in the field.
type SelectAllMsg struct{}

// ─── KeyMap ──────────────────────────────────────────────────────────────────

// KeyMap holds the keyboard shortcuts used by sinput.
type KeyMap struct {
	SelectLeft  key.Binding // shift+left  — extend selection left
	SelectRight key.Binding // shift+right — extend selection right
	SelectHome  key.Binding // shift+home  — extend selection to start
	SelectEnd   key.Binding // shift+end   — extend selection to end
	SelectAll   key.Binding // ctrl+a      — select all
	Copy        key.Binding // ctrl+c      — copy to clipboard
	Cut         key.Binding // ctrl+x      — cut to clipboard
	Paste       key.Binding // ctrl+v      — paste from clipboard
	Insert      key.Binding // insert      — toggle insert/overwrite mode
}

// DefaultKeyMap returns the standard key bindings for sinput.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		SelectLeft:  key.NewBinding(key.WithKeys("shift+left"), key.WithHelp("shift+left", "select left")),
		SelectRight: key.NewBinding(key.WithKeys("shift+right"), key.WithHelp("shift+right", "select right")),
		SelectHome:  key.NewBinding(key.WithKeys("shift+home"), key.WithHelp("shift+home", "select to start")),
		SelectEnd:   key.NewBinding(key.WithKeys("shift+end"), key.WithHelp("shift+end", "select to end")),
		SelectAll:   key.NewBinding(key.WithKeys("ctrl+a", "alt+a", "ctrl+alt+a"), key.WithHelp("alt+a", "select all")),
		Copy:        key.NewBinding(key.WithKeys("ctrl+c", "alt+c", "ctrl+alt+c"), key.WithHelp("alt+c", "copy")),
		Cut:         key.NewBinding(key.WithKeys("ctrl+x", "alt+x", "ctrl+alt+x"), key.WithHelp("alt+x", "cut")),
		Paste:       key.NewBinding(key.WithKeys("ctrl+v", "alt+v", "ctrl+alt+v"), key.WithHelp("alt+v", "paste")),
		Insert:      key.NewBinding(key.WithKeys("insert"), key.WithHelp("insert", "toggle insert/overwrite")),
	}
}

// Blink re-exports textinput.Blink so callers don't need to import both packages.
var Blink = textinput.Blink

// Model wraps textinput.Model and adds mouse-driven text selection.
type Model struct {
	textinput.Model

	// Selection state (all in logical rune positions)
	selActive   bool
	selStart    int // inclusive
	selEnd      int // exclusive
	selAnchor   int
	isSelecting bool // left button held, extending selection

	// Click tracking for multi-click
	clickTracker selection.ClickTracker[int]

	// Viewport maintained independently so we can compute visible slice for
	// selection rendering (the textinput's internal offset is private).
	viewOffset int

	// Selection highlight style. Defaults to inverted text colors.
	SelStyle lipgloss.Style

	// screenTextX is the absolute screen X of the first text character
	// (after border, padding, prompt). Set by SetScreenTextX().
	screenTextX int

	// KeyMap holds keyboard shortcut bindings.
	KeyMap KeyMap

	// Overwrite indicates insert (false) vs overwrite (true) mode.
	Overwrite bool
}

// New wraps an existing textinput.Model.  Configure the textinput first
// (CharLimit, Placeholder, EchoMode, Focus, Styles, etc.) then wrap it.
func New(ti textinput.Model) Model {
	m := Model{
		Model:    ti,
		SelStyle: lipgloss.NewStyle().Reverse(true),
		KeyMap:   DefaultKeyMap(),
	}
	// Use the hardware cursor (rendered by the terminal) instead of the
	// virtual cursor (a character rendered inside the view string).  The
	// hardware cursor supports shape changes (bar vs block) and doesn't
	// require a Blink command loop.
	m.SetVirtualCursor(false)
	return m
}

// SetScreenTextX records the absolute screen X coordinate of the first text
// character (i.e. after the outer border, inner border/padding, and prompt).
// Call this from GetHitRegions() each frame.
func (m *Model) SetScreenTextX(x int) { m.screenTextX = x }

// ScreenTextX returns the X recorded by SetScreenTextX.
func (m Model) ScreenTextX() int { return m.screenTextX }

// PromptWidth returns the visual width of the prompt string.
func (m Model) PromptWidth() int { return lipgloss.Width(m.Prompt) }

// IsSelecting reports whether a drag-selection is in progress.
func (m Model) IsSelecting() bool { return m.isSelecting }

// IsOverwrite reports whether the input is in overwrite (OVR) mode.
func (m Model) IsOverwrite() bool { return m.Overwrite }

// ToggleOverwrite switches between insert and overwrite mode without moving the cursor.
func (m *Model) ToggleOverwrite() { m.Overwrite = !m.Overwrite }

// CursorColumn returns the visual X offset of the cursor within the
// rendered textinput view (i.e. after prompt, within the text width).
// Returns 0 when the input is not focused.
func (m Model) CursorColumn() int {
	c := m.Cursor()
	if c == nil {
		return 0
	}
	return c.X
}

// SelectedText returns the currently selected text, or "" if no selection.
func (m Model) SelectedText() string {
	if !m.selActive {
		return ""
	}
	value := []rune(m.Value())
	s := clamp(m.selStart, 0, len(value))
	e := clamp(m.selEnd, 0, len(value))
	if s >= e {
		return ""
	}
	return string(value[s:e])
}

// masked reports whether the field hides what's typed.
func (m Model) masked() bool { return m.EchoMode != textinput.EchoNormal }

// shown returns the value's runes as the field draws them.
func (m Model) shown() []rune {
	value := []rune(m.Value())
	switch m.EchoMode {
	case textinput.EchoPassword:
		return []rune(strutil.Repeat(string(m.EchoCharacter), len(value)))
	case textinput.EchoNone:
		return nil
	}
	return value
}

// columnAt returns the position in the value of the character at screen column absX.
func (m Model) columnAt(absX int) int {
	value := m.shown()
	col := clamp(m.viewOffset, 0, len(value))
	x := absX - m.screenTextX
	for ; x < 0 && col > 0; col-- { // left of the text: scrolls back
		x++
	}
	for ; col < len(value); col++ {
		w := ansi.StringWidth(string(value[col]))
		if x < w {
			break
		}
		x -= w
	}
	return col
}

// HandleClick processes a left-click at absolute screen X (absX).
// Implements multi-click: 1=move cursor, 2=word, 3+=select all.
func (m *Model) HandleClick(absX int) {
	col := m.columnAt(absX)
	switch count := m.clickTracker.Track(col); {
	case count >= 3 || count == 2 && m.masked(): // where a hidden value's words are is hidden too
		m.selectRange(0, len([]rune(m.Value())))
	case count == 2:
		m.selectRange(selection.WordBoundsAt([]rune(m.Value()), col))
	default:
		// Move the cursor and start a potential drag.
		m.SetCursor(col)
		m.clearSelection()
		m.isSelecting = true
		m.selAnchor = col
	}
	m.syncViewport()
}

// selectRange selects the value's runes from start up to end.
func (m *Model) selectRange(start, end int) {
	m.selStart, m.selEnd, m.selAnchor = start, end, start
	m.selActive = start < end
	m.isSelecting = false
}

// selectAll selects the whole value, with the cursor at its end.
func (m *Model) selectAll() {
	n := len([]rune(m.Value()))
	m.selectRange(0, n)
	m.SetCursor(n)
	m.syncViewport()
}

// HandleDragTo extends the selection to absX during a left-button drag.
func (m *Model) HandleDragTo(absX int) {
	if !m.isSelecting {
		return
	}
	col := m.columnAt(absX)
	m.updateSelectionFromAnchor(col)
	m.SetCursor(col)
	m.syncViewport()
}

// CopyText returns what Copy and Cut take: the selection, or all of the value without
// one, and nothing from a field that hides its value.
func (m Model) CopyText() string {
	if m.masked() {
		return ""
	}
	if text := m.SelectedText(); text != "" {
		return text
	}
	return m.Value()
}

// copy puts CopyText on the clipboard.
func (m Model) copy() tea.Cmd {
	if text := m.CopyText(); text != "" {
		return clip.Copy(text)
	}
	return nil
}

// cut copies the text and deletes it.
func (m *Model) cut() tea.Cmd {
	cmd := m.copy()
	if cmd == nil {
		return nil
	}
	if m.selActive {
		m.deleteSelection()
	} else {
		m.SetValue("")
	}
	m.syncViewport()
	return cmd
}

// paste puts text in at the cursor, in place of the selection.
func (m *Model) paste(text string) {
	m.deleteSelection()
	value, pos, ins := []rune(m.Value()), m.Position(), []rune(text)
	m.SetValue(string(slices.Concat(value[:pos], ins, value[pos:])))
	m.SetCursor(pos + len(ins))
	m.syncViewport()
}

// EndDrag finalizes a drag-selection.
func (m *Model) EndDrag() { m.isSelecting = false }

// Update handles messages. Key events are forwarded to the embedded
// textinput (which manages cursor movement, typing, paste, etc.) after
// clearing or acting on any active selection.  Mouse events are handled here.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	var cmd tea.Cmd

	switch msg := msg.(type) {
	case tea.MouseMotionMsg:
		m.HandleDragTo(msg.X) // only while a click started a drag
		return m, nil

	case tea.MouseReleaseMsg:
		m.isSelecting = false
		return m, nil

	// ─── Context-menu clipboard messages ─────────────────────────────────────
	case PasteMsg:
		m.paste(msg.Text)
		return m, nil

	case CutMsg:
		cmd = m.cut()
		return m, cmd

	case SelectAllMsg:
		m.selectAll()
		return m, nil

	case tea.KeyPressMsg:
		// ─── Insert key: toggle insert/overwrite mode ─────────────────────────
		if key.Matches(msg, m.KeyMap.Insert) {
			m.Overwrite = !m.Overwrite
			return m, nil
		}

		// ─── Keyboard selection (shift+arrow/home/end) ────────────────────────
		if key.Matches(msg, m.KeyMap.SelectLeft, m.KeyMap.SelectRight,
			m.KeyMap.SelectHome, m.KeyMap.SelectEnd) {
			if !m.selActive {
				m.selAnchor = m.Position()
			}
			// Strip Shift so textinput moves the cursor without its own logic.
			stripped := msg
			stripped.Mod &^= tea.ModShift
			m.Model, cmd = m.Model.Update(stripped)
			m.updateSelectionFromAnchor(m.Position())
			m.syncViewport()
			return m, cmd
		}

		switch {
		case key.Matches(msg, m.KeyMap.SelectAll):
			m.selectAll()
			return m, nil
		case key.Matches(msg, m.KeyMap.Copy):
			return m, m.copy()
		case key.Matches(msg, m.KeyMap.Cut):
			cmd = m.cut()
			return m, cmd
		case key.Matches(msg, m.KeyMap.Paste):
			if text, err := clipboard.ReadAll(); err == nil && text != "" {
				m.paste(text)
			}
			return m, nil
		}

		// ─── Selection-aware delete / printable-replace ───────────────────────
		if m.selActive {
			km := m.Model.KeyMap
			if key.Matches(msg, km.DeleteCharacterBackward, km.DeleteCharacterForward,
				km.DeleteWordBackward, km.DeleteWordForward,
				km.DeleteAfterCursor, km.DeleteBeforeCursor) {
				m.deleteSelection()
				m.syncViewport()
				return m, nil
			}
			if msg.Text != "" {
				m.deleteSelection() // what's typed takes its place
			} else {
				m.clearSelection()
			}
		}
	}

	// ─── Overwrite mode: replace char at cursor instead of inserting ──────
	if kp, ok := msg.(tea.KeyPressMsg); ok && m.Overwrite && kp.Text != "" {
		val := []rune(m.Value())
		pos := m.Position()
		ins := []rune(kp.Text)
		newVal := slices.Concat(val[:pos], ins, val[min(pos+len(ins), len(val)):])
		m.SetValue(string(newVal))
		m.SetCursor(pos + len(ins))
		m.syncViewport()
		return m, nil
	}

	// Delegate to the embedded textinput for all other messages.
	m.Model, cmd = m.Model.Update(msg)
	m.syncViewport()
	return m, cmd
}

// View draws the field, with any selection highlighted. Its text is wrapped with
// console.Literal, as a dialog renders its content, input fields included, for style tags.
func (m Model) View() string {
	if !m.selActive {
		return console.Literal(m.Model.View())
	}

	value := m.shown()
	n := len(value)
	w := m.Width()

	// Compute visible window
	off := m.viewOffset
	offRight := n
	if w > 0 {
		offRight = min(n, off+w)
	}
	visible := value[min(off, offRight):offRight]

	// Selection bounds within the visible window
	selS := clamp(m.selStart-off, 0, len(visible))
	selE := clamp(m.selEnd-off, 0, len(visible))

	styles := m.Styles()
	var st textinput.StyleState
	if m.Focused() {
		st = styles.Focused
	} else {
		st = styles.Blurred
	}
	textSt := st.Text.Inline(true)
	promptSt := st.Prompt.Inline(true)

	var sb strings.Builder
	sb.WriteString(promptSt.Render(m.Prompt))
	if selS > 0 {
		sb.WriteString(textSt.Render(string(visible[:selS])))
	}
	if selE > selS {
		sb.WriteString(m.SelStyle.Render(string(visible[selS:selE])))
	}
	if selE < len(visible) {
		sb.WriteString(textSt.Render(string(visible[selE:])))
	}
	return console.Literal(sb.String())
}

// ─── helpers ────────────────────────────────────────────────────────────────

func (m *Model) clearSelection() {
	m.selActive = false
	m.isSelecting = false
}

// updateSelectionFromAnchor sets selStart/selEnd based on the relationship
// between newPos and the stored selAnchor, then updates selActive.
func (m *Model) updateSelectionFromAnchor(newPos int) {
	if newPos <= m.selAnchor {
		m.selStart = newPos
		m.selEnd = m.selAnchor
	} else {
		m.selStart = m.selAnchor
		m.selEnd = newPos
	}
	m.selActive = m.selStart < m.selEnd
}

func (m *Model) deleteSelection() {
	if !m.selActive {
		return
	}
	value := []rune(m.Value())
	s := clamp(m.selStart, 0, len(value))
	e := clamp(m.selEnd, 0, len(value))
	if s >= e {
		return
	}
	m.SetValue(string(value[:s]) + string(value[e:]))
	m.SetCursor(s)
	m.clearSelection()
}

// syncViewport keeps m.viewOffset consistent with the textinput cursor so that
// the cursor stays within the visible window for our custom rendering path.
func (m *Model) syncViewport() {
	pos := m.Position()
	n := len([]rune(m.Value()))
	w := m.Width()
	if w <= 0 || n <= w {
		m.viewOffset = 0
		return
	}
	if pos < m.viewOffset {
		m.viewOffset = pos
	} else if pos >= m.viewOffset+w {
		m.viewOffset = pos - w + 1
	}
	m.viewOffset = clamp(m.viewOffset, 0, max(0, n-w))
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
