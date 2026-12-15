package classic

import (
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	semstyle "github.com/GhostWriters/semstyle/lg"

	"DockSTARTer2/internal/strutil"
	"DockSTARTer2/internal/tui/components/sinput"
)

// SetInputEditing starts or stops editing in an input section (see
// NewSinputSection). While not editing it stays focused, but shows no
// cursor and leaves every key but EditInput (and clicks, which also resume
// editing) to its parent, so plain keys navigate. It edits again whenever
// it gains focus.
func (m *MenuModel) SetInputEditing(editing bool) {
	if m.inputIdle == !editing {
		return
	}
	m.inputIdle = !editing
	m.InvalidateCache()
}

// InputEditing reports whether an input section is editing (see
// SetInputEditing).
func (m *MenuModel) InputEditing() bool { return m.textInput && !m.inputIdle }

// SetInsOvrLabel draws an input section's insert/overwrite mode ("INS" or
// "OVR") in its bottom border while it's editing.
func (m *MenuModel) SetInsOvrLabel(on bool) {
	m.insOvrLabel = on
	m.InvalidateCache()
}

// SetInputPrompt draws prompt (">" by default) before an input section's
// field (see NewSinputSection) in the Prompt style.
func (m *MenuModel) SetInputPrompt(prompt string) {
	m.inputPrompt = prompt
	m.InvalidateCache()
}

// SetInputPromptMarkup draws markup, with its own style tags, as an input
// section's prompt instead of SetInputPrompt's text in the Prompt style;
// "" goes back to that.
func (m *MenuModel) SetInputPromptMarkup(markup string) {
	if m.inputPromptMarkup != markup {
		m.inputPromptMarkup = markup
		m.InvalidateCache()
	}
}

// SetInputTextColumn starts an input section's text at column col inside its
// box, whatever the prompt's length: the prompt is right-aligned to end just
// before it, a longer one using the box's left padding, so the text doesn't
// move when the prompt changes. 0 goes back to the prompt after the padding.
func (m *MenuModel) SetInputTextColumn(col int) {
	if m.inputTextColumn != col {
		m.inputTextColumn = col
		m.InvalidateCache()
	}
}

// SetInputPrompts lists the prompts (styled markup, as SetInputPromptMarkup
// takes) an input section can show. With more than one, its text starts
// after room for the widest and a space (see SetInputTextColumn), so it
// doesn't move when the prompt changes; with one or none, the standard
// layout. A prompt shown but not listed is still drawn, pushing the text.
func (m *MenuModel) SetInputPrompts(prompts ...string) {
	col := 0
	if len(prompts) > 1 {
		for _, p := range prompts {
			col = max(col, lipgloss.Width(GetPlainText(p))+1)
		}
	}
	m.SetInputTextColumn(col)
}

// InputPromptColumn returns the column inside an input section's box where
// its prompt was last drawn, for placing the terminal cursor and clicks.
func (m *MenuModel) InputPromptColumn() int { return m.inputPromptCol }

// SetInputHelp sets the help for an input section's text region.
func (m *MenuModel) SetInputHelp(help *HelpContext) { m.inputHelp = help }

// InputCursorX returns the terminal cursor's column in an input section,
// from its box's left edge: the border, the prompt's column, then the
// field's cursor column, which counts the prompt.
func (m *MenuModel) InputCursorX() int {
	if m.inputField == nil {
		return 0
	}
	return GetLayout().SingleBorder() + m.inputPromptCol + m.inputField.CursorColumn()
}

// InputTextX returns where an input section's text starts on screen, for a
// box whose left edge is at offsetX.
func (m *MenuModel) InputTextX(offsetX int) int {
	if m.inputField == nil {
		return offsetX
	}
	return offsetX + GetLayout().SingleBorder() + m.inputPromptCol + m.inputField.PromptWidth()
}

// SetInputControls draws controls at the right of an input section's row
// (see NewSinputSection), narrowing the input to fit, with hit region IDs
// from InputControlID.
func (m *MenuModel) SetInputControls(controls func() []TitleControl) {
	m.inputControls = controls
	m.InvalidateCache()
}

// InputControlID returns the hit region ID of input control i.
func (m *MenuModel) InputControlID(i int) string { return m.id + ".inputctl" + strconv.Itoa(i) }

// inputControlPieces returns the input controls as drawn, and their total
// width with a space between each and before the first.
func (m *MenuModel) inputControlPieces() ([]TitleControl, []string, int) {
	if m.inputControls == nil {
		return nil, nil, 0
	}
	controls := m.inputControls()
	pieces := titleControlPiecesFor(controls, nil, GetActiveContext(), false)
	width := 0
	for _, p := range pieces {
		width += 1 + WidthWithoutZones(p)
	}
	return controls, pieces, width
}

// NewSinputSection creates a MenuModel content section that renders a sinput
// (text input field) inside a titled bordered box, matching the style used by
// the set-value dialog's "Current Value" section.
// The returned *sinput.Model pointer is kept in sync by the section's interceptor;
// read inp.Value() to get the current text.
func NewSinputSection(id, title, initialValue string) (*MenuModel, *sinput.Model) {
	return newSinputSectionWithEcho(id, title, initialValue, textinput.EchoNormal)
}

// NewPasswordSinputSection is like NewSinputSection but masks input with '*',
// matching the password mode the prompt dialog's sensitive inputs use.
func NewPasswordSinputSection(id, title, initialValue string) (*MenuModel, *sinput.Model) {
	return newSinputSectionWithEcho(id, title, initialValue, textinput.EchoPassword)
}

func newSinputSectionWithEcho(id, title, initialValue string, echoMode textinput.EchoMode) (*MenuModel, *sinput.Model) {
	ti := textinput.New()
	if echoMode == textinput.EchoPassword {
		ti.EchoMode = textinput.EchoPassword
		ti.EchoCharacter = '*'
	}
	ti.SetValue(initialValue)
	ti.CursorEnd()
	ti.CharLimit = 128
	ti.Focus()

	ti.SetStyles(sinputStyles(false, false))

	inp := sinput.New(ti)
	inpPtr := &inp

	m := NewMenuModel(id, title, "", nil)
	m.textInput = true
	m.inputField = inpPtr
	m.SetSubMenuMode(true)
	m.SetVariableHeight(false)
	m.SetIsDialog(false)
	m.SetButtons([]ButtonDef{})
	m.SetMaximized(true)
	m.SetShowLockGutter(false)
	m.SetNoLeftMargin(true)

	m.inputPrompt = ">"
	m.ContentRenderer = func(contentWidth int) string {
		// Resolved on each render, so the input follows the active theme and
		// the section's focus, editing, and disabled state. The prompt sits
		// outside the field, which has a column each side: plain, or the
		// focused-row brackets while focused but not editing.
		ctx := GetActiveContext()
		editing := m.focusedSub && m.InputEditing() && !m.disabled
		idle := m.focusedSub && !m.InputEditing() && !m.disabled
		outside := inputFieldStyle(m.disabled, false)
		area := inputFieldStyle(m.disabled, editing)
		if idle {
			area = inputFieldFocusedStyle()
		}
		ts := sinputStyles(m.disabled, editing)
		ts.Focused.Prompt, ts.Blurred.Prompt = outside, outside
		ts.Focused.Text, ts.Blurred.Text = area, area
		(*inpPtr).SetStyles(ts)
		if m.insOvrLabel {
			m.bottomBorderLabel = ""
			if m.InputEditing() {
				m.bottomBorderLabel = "INS"
				if (*inpPtr).IsOverwrite() {
					m.bottomBorderLabel = "OVR"
				}
			}
		}
		left, right := outside.Render(" "), outside.Render(" ")
		if idle && ctx.MenuBrackets {
			open, closeCh := bracketGlyphs(ctx)
			left = RenderThemeText("{{[-]}}{{|TagBrackets|}}"+open+"{{[-]}}", outside)
			right = RenderThemeText("{{[-]}}{{|TagBrackets|}}"+closeCh+"{{[-]}}", outside)
		}
		promptMarkup := "{{|Prompt|}}" + m.inputPrompt + "{{[-]}}"
		if m.inputPromptMarkup != "" {
			promptMarkup = m.inputPromptMarkup
		}
		prefix := RenderThemeText(promptMarkup, outside) + left
		// Prompt stays set so PromptWidth places clicks; the field is drawn
		// without it, so the area style stays off the prompt and brackets.
		(*inpPtr).Prompt = prefix
		prefixWidth := (*inpPtr).PromptWidth()
		dialog := GetStyles().Dialog
		_, pieces, controlsWidth := m.inputControlPieces()
		// The prompt starts after the left padding, or, with a text column
		// set, wherever it ends just before that column.
		m.inputPromptCol = 1
		if m.inputTextColumn > 0 {
			m.inputPromptCol = max(m.inputTextColumn-prefixWidth, 0)
		}
		lead := dialog.Render(strutil.Repeat(" ", m.inputPromptCol))
		// Without controls the field runs to the right bracket's column, the
		// last before the border; with them, the right padding follows them.
		padRight := 0
		if len(pieces) > 0 {
			padRight = 1
		}
		inputWidth := max(contentWidth-m.inputPromptCol-padRight-controlsWidth, 2)
		// The text scrolls within the field; the right column and the
		// cursor take one each.
		(*inpPtr).SetWidth(max(inputWidth-prefixWidth-2, 1))
		(*inpPtr).Prompt = ""
		// The cell under the terminal cursor has no style of its own.
		view := MaintainBackground((*inpPtr).View(), area)
		(*inpPtr).Prompt = prefix
		fieldWidth := max(inputWidth-1-prefixWidth, 1)
		row := lead + prefix + area.Width(fieldWidth).MaxWidth(fieldWidth).Render(view) + right
		if len(pieces) == 0 {
			return dialog.Width(contentWidth).Render(row)
		}
		space := dialog.Render(" ")
		return dialog.Width(contentWidth).PaddingRight(1).Render(row + space + strings.Join(pieces, space))
	}

	// Register a hit region covering the input text line so click-to-position and
	// drag-to-select work. Y=1 is the content row inside the section's top border.
	// Also sets screenTextX each frame so sinput can translate absolute X → char offset.
	m.ExtraHitRegions = func(offsetX, offsetY, baseZ int) []HitRegion {
		layout := GetLayout()
		(*inpPtr).SetScreenTextX(m.InputTextX(offsetX))
		controls, pieces, controlsWidth := m.inputControlPieces()
		regions := []HitRegion{{
			ID:     id + ".sinput",
			X:      offsetX + layout.SingleBorder(),
			Y:      offsetY + layout.SingleBorder(), // content row inside top border
			Width:  m.width - layout.BorderWidth() - controlsWidth,
			Height: 1,
			ZOrder: baseZ + 15,
			Label:  title,
			Help:   m.inputHelp,
			// The input's own menu.
			RightClick: true,
		}}
		// The controls end one column (the padding) before the right border.
		x := offsetX + m.width - layout.SingleBorder() - 1 - controlsWidth
		for i, p := range pieces {
			x++
			w := WidthWithoutZones(p)
			regions = append(regions, HitRegion{ID: m.InputControlID(i), X: x, Y: offsetY + layout.SingleBorder(),
				Width: w, Height: 1, ZOrder: baseZ + 20, Label: controls[i].Help})
			x += w
		}
		// The INS/OVR label, with its tees.
		if m.bottomBorderLabel != "" {
			lx, lw := LabeledBottomBorderSpan(m.bottomBorderLabel)
			regions = append(regions, HitRegion{ID: id + "." + IDInsOvr, X: offsetX + lx, Y: offsetY + m.height - 1,
				Width: lw, Height: 1, ZOrder: baseZ + 20, Label: "INS/OVR",
				Help: &HelpContext{ItemTitle: "Insert/Overwrite", ItemText: "Toggle between insert and overwrite mode."}})
		}
		return regions
	}

	m.SetUpdateInterceptor(func(msg tea.Msg, menu *MenuModel) (tea.Cmd, bool) {
		switch msg := msg.(type) {
		case tea.KeyPressMsg:
			if m.inputIdle {
				if key.Matches(msg, Keys.EditInput) {
					menu.SetInputEditing(true)
					return nil, true
				}
				return nil, false
			}
			if (key.Matches(msg, Keys.CycleTab) || key.Matches(msg, Keys.CycleShiftTab)) && !IsTypedText(msg) || key.Matches(msg, Keys.Enter) {
				return nil, false
			}
			newInp, cmd := (*inpPtr).Update(msg)
			*inpPtr = newInp
			menu.InvalidateCache()
			return cmd, true
		case sinput.PasteMsg, sinput.CutMsg, sinput.SelectAllMsg:
			if m.inputIdle {
				return nil, false
			}
			newInp, cmd := (*inpPtr).Update(msg)
			*inpPtr = newInp
			menu.InvalidateCache()
			return cmd, true
		case LayerHitMsg:
			if msg.ID == id+"."+IDInsOvr {
				if msg.Button == tea.MouseLeft {
					(*inpPtr).ToggleOverwrite()
					menu.InvalidateCache()
				}
				return nil, true
			}
			switch msg.Button {
			case tea.MouseLeft:
				menu.SetInputEditing(true)
				(*inpPtr).HandleClick(msg.X)
				menu.InvalidateCache()
			case tea.MouseRight:
				return ShowInputContextMenuWithTitle(*inpPtr, title, m.inputHelp, msg.X, msg.Y, 9999, 9999), true
			}
			return nil, true
		case tea.MouseClickMsg:
			if msg.Button == tea.MouseLeft {
				(*inpPtr).HandleClick(msg.X)
				menu.InvalidateCache()
			}
			return nil, true
		case tea.MouseReleaseMsg:
			newInp, cmd := (*inpPtr).Update(msg)
			*inpPtr = newInp
			menu.InvalidateCache()
			return cmd, true
		case tea.MouseMotionMsg:
			if (*inpPtr).IsSelecting() {
				newInp, cmd := (*inpPtr).Update(msg)
				*inpPtr = newInp
				menu.InvalidateCache()
				return cmd, true
			}
		}
		return nil, false
	})

	return m, inpPtr
}

// NewNumberSinputSection is like NewSinputSection but restricts input to digits only.
// Up/Down arrow support (increment/decrement) can be added later.
func NewNumberSinputSection(id, title, initialValue string) (*MenuModel, *sinput.Model) {
	m, inp := NewSinputSection(id, title, initialValue)
	prev := m.Interceptor
	m.SetUpdateInterceptor(func(msg tea.Msg, menu *MenuModel) (tea.Cmd, bool) {
		if kp, ok := msg.(tea.KeyPressMsg); ok {
			if kp.Text != "" {
				for _, r := range kp.Text {
					if r < '0' || r > '9' {
						return nil, true // swallow non-digit printable input
					}
				}
			}
		}
		return prev(msg, menu)
	})
	return m, inp
}

// SinputSectionInit returns the Init cmd for a sinput section (blink cursor).
func SinputSectionInit() tea.Cmd {
	return sinput.Blink
}

// sinputStyles returns an input section's text styles for the active
// theme (see inputFieldStyle).
func sinputStyles(disabled, editing bool) textinput.Styles {
	field := inputFieldStyle(disabled, editing)
	ts := textinput.DefaultStyles(true)
	ts.Focused.Prompt, ts.Focused.Text = field, field
	ts.Blurred.Prompt, ts.Blurred.Text = field, field
	ts.Cursor.Color = TextCursorColor()
	return ts
}

// InputFieldStyle returns a text input's field style (see
// inputFieldStyle), for inputs drawn outside an input section.
func InputFieldStyle(editing bool) lipgloss.Style { return inputFieldStyle(false, editing) }

// InputTextStyles returns a text input's text styles (see
// inputFieldStyle), for inputs drawn outside an input section.
func InputTextStyles(editing bool) textinput.Styles { return sinputStyles(false, editing) }

// inputFieldFocusedStyle returns the field style of an input focused but not
// editing: InputFieldFocused, filled in from the dialog style.
func inputFieldFocusedStyle() lipgloss.Style {
	return styleWithFallback("InputFieldFocused", GetStyles().Dialog)
}

// inputFieldStyle returns an input's field style for the active theme:
// while editing, InputField, filled in from the dialog style, so the field
// stands out while text is being typed into it; otherwise, or where the
// theme leaves InputField unset, Item's text on the dialog background. Its
// disabled form (see ResolveDisabledStyle) when disabled.
func inputFieldStyle(disabled, editing bool) lipgloss.Style {
	dialog := GetStyles().Dialog
	if !editing || semstyle.GetRawTagCode("InputField") == "" {
		item := GetStyles().ItemNormal
		if disabled {
			item, _ = ResolveDisabledStyle("Item")
		}
		return item.Background(dialog.GetBackground())
	}
	if !disabled {
		return styleWithFallback("InputField", dialog)
	}
	field, _ := ResolveDisabledStyle("InputField")
	if _, noBG := field.GetBackground().(lipgloss.NoColor); noBG {
		field = field.Background(dialog.GetBackground())
	}
	if _, noFG := field.GetForeground().(lipgloss.NoColor); noFG {
		field = field.Foreground(dialog.GetForeground())
	}
	return field
}
