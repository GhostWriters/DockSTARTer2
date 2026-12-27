package classic

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// ─── View ─────────────────────────────────────────────────────────────────────

// SyncInputPrompt brings the Command box's input section up to date with the
// panel: its focus, editing or idle state, whether a session locks it, its
// title, and its prompt, which follows what's typed (!, !!) in the System
// Console. Needs a pointer receiver and must run once per frame before
// ViewString or GetInputCursor, both value-receiver methods (call it via
// &AppModel.panel).
func (m *PanelModel) SyncInputPrompt() {
	sec := m.inputSection
	sec.SetSubFocused(m.Focused && m.InputFocused)
	sec.SetInputEditing(!m.inputIdle)
	sec.SetDisabled(m.CommandInProgress())
	title := "Command"
	if m.PanelMode == "system" {
		title = "Command (! = System command, !! = Elevated system command)"
	}
	sec.SetTitle(title)
	// In the System Console the prompt follows what's typed (! or !!); the
	// section keeps the text still across them. The Console only shows >.
	if m.PanelMode == "system" {
		sec.SetInputPrompts(panelPrompt, panelShellPrompt, panelSudoPrompt)
	} else {
		sec.SetInputPrompts(panelPrompt)
	}
	typed := strings.TrimSpace(m.Input.Value())
	var prompt string
	switch {
	case m.CommandInProgress():
		marker := lockedMarker
		if !GetActiveContext().LineCharacters {
			marker = lockedMarkerAscii
		}
		prompt = "{{|MarkerLocked|}}" + marker + " Session active — input locked{{[-]}}"
	case m.PanelMode == "system" && strings.HasPrefix(typed, "!!"):
		prompt = panelSudoPrompt
	case m.PanelMode == "system" && strings.HasPrefix(typed, "!"):
		prompt = panelShellPrompt
	default:
		prompt = panelPrompt
	}
	sec.SetInputPromptMarkup(prompt)
	// The field's text changes outside the section (see updateInput).
	sec.InvalidateCache()
}

func (m PanelModel) ViewString() string {
	if m.Height() <= 0 {
		return ""
	}
	ctx := GetActiveContext()
	title := m.Title()

	upGlyph, dnGlyph := resizeUpWidget, resizeDnWidget
	if !ctx.LineCharacters {
		upGlyph, dnGlyph = resizeUpWidgetAscii, resizeDnWidgetAscii
	}
	panelBorderStyle := SemanticRawStyle("PanelBorder")
	baseStyle := ctx.BorderFlags.Apply(panelBorderStyle)

	// Input box occupies 3 rows (top border + 1 content + bottom border).
	hasInput := m.HasInputBox()
	vpH := m.ViewportHeight()
	if m.Sv.Height() != vpH {
		m.Sv.SetSize(m.Sv.Width(), vpH)
	}
	if m.Sv.Width() != m.width-panelSideWidth {
		m.Sv.SetSize(m.width-panelSideWidth, vpH)
	}

	// The content area uses the output tint; the borders and scrollbar keep
	// the session's own.
	output := OutputConsoleStyle()
	m.Sv.SetStyle(lipgloss.NewStyle().
		Background(output.GetBackground()).
		Foreground(output.GetForeground()))

	// The log sits between the panel's side borders; the scrollbar goes on
	// the right one once the title row is on top (see below).
	focused := m.Focused || m.TitleBarFocused()
	border := TopBorderBoxBorder(focused, ctx)
	sideStyle := ctx.BorderFlags.Apply(panelBorderStyle)
	left, right := sideStyle.Render(border.Left), sideStyle.Render(border.Right)
	logRows := strings.Split(MaintainBackground(m.Sv.View(), output), "\n")
	for i, row := range logRows {
		logRows[i] = left + row + right
	}
	vpView := strings.Join(logRows, "\n")

	// The Command box: an input section (see SyncInputPrompt) between the
	// panel's side borders, which run on past it; the panel has no bottom
	// border.
	var inputBox string
	if hasInput {
		rows := strings.Split(strings.TrimSuffix(m.inputSection.ViewString(), "\n"), "\n")
		for i, row := range rows {
			rows[i] = left + row + "\x1b[m" + right
		}
		inputBox = strings.Join(rows, "\n")
	}

	panelTitleStyle := SemanticRawStyle("PanelTitle")

	// Sep between resize widgets uses the console border color, not the dialog border color.
	lineChar := "─"
	if !ctx.LineCharacters {
		lineChar = "-"
	}
	rightTitle := ""
	rightSuffix := ""
	if m.Expanded {
		upTag, dnTag := "IconResizeUpInactive", "IconResizeDnInactive"
		if m.PressedWidget() == PanelWidgetUp {
			upTag = "IconPressed"
		} else if m.PressedWidget() == PanelWidgetDn {
			dnTag = "IconPressed"
		} else if m.TitleBarFocused() {
			if m.ActiveWidget() == PanelWidgetUp {
				upTag = "IconFocused"
			} else {
				dnTag = "IconFocused"
			}
		}
		iconStr := lineChar +
			"{{|" + upTag + "|}}[" + upGlyph + "]{{[-]}}" +
			lineChar +
			"{{|" + dnTag + "|}}[" + dnGlyph + "]{{[-]}}"
		pct := int(m.Sv.ScrollPercent() * 100)
		rightTitle = fmt.Sprintf(" %3d%% ", pct)
		rightSuffix = RenderThemeText(iconStr, baseStyle)
	}

	spinIndL, spinIndR, isChanged := m.currentSpinnerMarker()
	changedFlag := ""
	if isChanged {
		changedFlag = "1"
	}
	out := RenderTopBorderBoxCtx(title, rightTitle, rightSuffix, vpView, m.width, focused, panelTitleStyle, panelBorderStyle, ctx, spinIndL, changedFlag, spinIndR)
	out = ScrollbarOnBorder(nil, out, true, false, m.Sv.TotalLineCount(), vpH, m.Sv.YOffset(), ctx.LineCharacters, sideStyle.GetBackground())
	if hasInput {
		out += "\n" + inputBox
	}
	return out
}

// Layers returns a single layer with the panel content for visual compositing.
func (m PanelModel) Layers() []*lipgloss.Layer {
	return []*lipgloss.Layer{
		lipgloss.NewLayer(m.ViewString()).Z(ZPanel).ID(IDPanel),
	}
}

// View renders the panel at its current height.
func (m PanelModel) View() tea.View {
	return tea.NewView(m.ViewString())
}

// panelSideWidth is the columns the panel's side borders take from the log.
const panelSideWidth = 2

// panelInputBoxHeight is the Command box's height: a bordered row.
const panelInputBoxHeight = 3

// The Command box's prompts: the usual one, and the System Console's while
// ! (a shell command) or !! (a sudo one) is typed (see SyncInputPrompt).
const (
	panelPrompt      = "{{|Prompt|}}>{{[-]}}"
	panelShellPrompt = "{{|PromptShell|}}!>{{[-]}}"
	panelSudoPrompt  = "{{|PromptSudo|}}!!>{{[-]}}"
)
