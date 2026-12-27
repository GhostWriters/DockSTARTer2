package tui

import (
	"slices"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/tui/components/sinput"
)

// promptDialogModel asks for a line of text or a password, a menu with the
// question as its text and an input box. It closes with a promptResultMsg.
type promptDialogModel struct {
	*displayengine.MenuModel
	question     string
	inputSection *displayengine.MenuModel
	input        *sinput.Model
	// saved is the setting's saved value, shown on the box's bottom border
	// (see savedLabel); "" for none.
	saved string
}

type promptResultMsg struct {
	result    string
	confirmed bool
}

func newPromptDialog(title, question string, sensitive bool, value console.PromptValue) *promptDialogModel {
	initial := value.Initial
	m := &promptDialogModel{question: question}
	if sensitive {
		m.inputSection, m.input = displayengine.NewPasswordSinputSection("prompt_dialog_input", "Password", initial)
	} else {
		m.inputSection, m.input = displayengine.NewSinputSection("prompt_dialog_input", "", initial)
		m.saved = value.Saved
	}
	m.inputSection.SetInsOvrLabel(true)

	buttons := []displayengine.ButtonDef{
		{Label: "OK", ZoneID: "btn-select", Action: displayengine.Do(func() tea.Cmd {
			return closeWith(promptResultMsg{result: m.input.Value(), confirmed: true})
		}), Help: "Confirm.",
			// A prefilled value left as it is changes nothing; an empty
			// prompt's answer can be empty.
			Disabled: func() bool { return initial != "" && m.input.Value() == initial }},
		{Label: "Cancel", ZoneID: "btn-cancel", Action: closeWith(promptResultMsg{}), Help: "Cancel."},
	}
	if m.saved != "" {
		// Reset, its title icon and Alt+R put the saved value back.
		buttons = slices.Insert(buttons, 1, displayengine.ButtonDef{
			Label: "Reset", ZoneID: displayengine.IDResetButton, Action: displayengine.Do(m.reset),
			Disabled: func() bool { return m.input.Value() == m.saved }, Help: "Put the saved value back.",
		})
	}
	m.MenuModel = newQuestionDialog("prompt_dialog", title, question, buttons, 0)
	m.SetDisabledEnterFallback("btn-cancel")
	if m.saved != "" {
		m.ConfigureWidgets(displayengine.ResetIconPressing(m.MenuModel, displayengine.IDResetButton, displayengine.Do(m.reset)), displayengine.WidgetHelp, displayengine.WidgetClose)
	}
	m.AddContentSection(m.inputSection) // takes the focus
	if sensitive {
		disclaimer := displayengine.NewPlainTextSection("prompt_dialog_disclaimer", "(password will not be logged)")
		disclaimer.SetPlainTextStyle("{{|Highlight|}}", 0)
		m.AddContentSection(disclaimer)
	}
	return m
}

// savedLabel returns the box's bottom border label for the saved value:
// between the changed markers while the typed text differs, else between
// spaces, so it doesn't move.
func (m *promptDialogModel) savedLabel() string {
	if m.saved == "" {
		return ""
	}
	ctx := displayengine.GetActiveContext()
	text := ctx.TagKey.Bold(true).Render("Saved: " + m.saved)
	if m.input.Value() == m.saved {
		return " " + text + " "
	}
	l, r := displayengine.RenderChangedMarkers(ctx)
	return l + text + r
}

// Init implements tea.Model
func (m *promptDialogModel) Init() tea.Cmd { return sinput.Blink }

// reset puts the saved value back in the box.
func (m *promptDialogModel) reset() tea.Cmd {
	m.input.SetValue(m.saved)
	m.input.CursorEnd()
	m.inputSection.InvalidateCache()
	m.ClearProcessingState()
	return nil
}

// Update implements tea.Model
func (m *promptDialogModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if msg, ok := msg.(tea.KeyPressMsg); ok && m.saved != "" &&
		(key.Matches(msg, displayengine.Keys.ResetSection) || key.Matches(msg, displayengine.Keys.ResetAll)) {
		return m, m.SetProcessingBtnDeferred(displayengine.IDResetButton, displayengine.Do(m.reset))
	}
	_, cmd := m.MenuModel.Update(msg)
	return m, cmd
}

// ViewString implements ViewStringer for overlay compositing
func (m *promptDialogModel) ViewString() string {
	m.inputSection.SetBottomBorderRightLabel(m.savedLabel())
	return m.MenuModel.ViewString()
}

// SetSize implements sizing. The input box takes any width it gets, so the dialog
// has one of its own, 60, or more when the question needs it, such as one with a
// command line in it.
func (m *promptDialogModel) SetSize(width, height int) {
	layout := displayengine.GetLayout()
	border := layout.BorderWidth() + layout.ContentMarginWidth()
	// SectionNaturalWidth goes by the text's width, without border and margin.
	needed := m.GetContentSections()[0].SectionNaturalWidth(max(width-border, 1)) + border
	m.MenuModel.SetSize(min(max(needed, 60), width), height)
}

// SetFocused propagates focus state, to the sections too: the input box only takes
// keys with it.
func (m *promptDialogModel) SetFocused(f bool) {
	m.MenuModel.SetFocused(f)
	m.ApplySectionFocus()
}

// HelpContext implements displayengine.HelpContextProvider: what the dialog asks,
// whatever has the focus in it.
func (m *promptDialogModel) HelpContext(int) displayengine.HelpContext {
	return displayengine.HelpContext{ScreenName: m.Title(), PageText: m.question}
}

// GetInputCursor returns the cursor position (relative to dialog top-left),
// cursor shape, and whether the cursor should be shown.
// Implements InputCursorProvider for AppModel.View().
func (m *promptDialogModel) GetInputCursor() (relX, relY int, shape tea.CursorShape, ok bool) {
	sections := m.GetContentSections()
	inputIdx := slices.Index(sections, displayengine.Content(m.inputSection))
	if m.GetFocusedSection() != inputIdx {
		return 0, 0, tea.CursorBar, false
	}

	layout := displayengine.GetLayout()
	relY = layout.SingleBorder()
	if m.Layout.LargeTitleBar {
		relY += displayengine.LargeTitleBarOverhead
	}
	contentWidth := m.Width() - layout.BorderWidth() - layout.ContentMarginWidth()
	for _, above := range sections[:inputIdx] {
		relY += above.SectionHeight(contentWidth)
	}
	relY += layout.SingleBorder()

	relX = layout.SingleBorder() + layout.ContentSideMargin + m.inputSection.InputCursorX() // inside the dialog's border and margin
	shape = tea.CursorBar
	if m.input.IsOverwrite() {
		shape = tea.CursorBlock
	}
	return relX, relY, shape, true
}
