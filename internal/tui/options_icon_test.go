package tui

import (
	"context"
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
)

// fakeScreen is a bare screen that records the messages it gets.
type fakeScreen struct {
	id     string
	escape tea.Cmd // EscapeAction's command; nil goes Back
	got    []tea.Msg
}

func (s *fakeScreen) Init() tea.Cmd { return nil }
func (s *fakeScreen) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	s.got = append(s.got, msg)
	return s, nil
}
func (s *fakeScreen) View() tea.View      { return tea.NewView("") }
func (s *fakeScreen) Title() string       { return s.id }
func (s *fakeScreen) HelpText() string    { return "" }
func (s *fakeScreen) SetSize(int, int)    {}
func (s *fakeScreen) IsMaximized() bool   { return false }
func (s *fakeScreen) MenuName() string    { return s.id }
func (s *fakeScreen) IsDestructive() bool { return false }
func (s *fakeScreen) ID() string          { return s.id }

func (s *fakeScreen) EscapeAction() tea.Cmd {
	if s.escape != nil {
		return s.escape
	}
	return func() tea.Msg { return NavigateBackMsg{} }
}

// pump sends msg to m, then feeds back the navigation messages its commands
// return, as the program would, until none are left.
func pump(t *testing.T, m *AppModel, msg tea.Msg) {
	t.Helper()
	queue := []tea.Msg{msg}
	for steps := 0; len(queue) > 0; steps++ {
		if steps > 50 {
			t.Fatal("navigation never settled")
		}
		next := queue[0]
		queue = queue[1:]
		_, cmd := m.Update(next)
		queue = append(queue, navMsgs(cmd)...)
	}
}

// navMsgs runs cmd and returns the navigation messages it gives, skipping
// commands that wait (ticks) and anything else.
func navMsgs(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	ch := make(chan tea.Msg, 1)
	go func() { ch <- cmd() }()
	var msg tea.Msg
	select {
	case msg = <-ch:
	case <-time.After(50 * time.Millisecond):
		return nil
	}
	switch msg := msg.(type) {
	case tea.BatchMsg:
		var out []tea.Msg
		for _, c := range msg {
			out = append(out, navMsgs(c)...)
		}
		return out
	case NavigateMsg, NavigateBackMsg, ShowOptionsMsg, openFromIconMsg:
		return []tea.Msg{msg}
	}
	return nil
}

// iconModel returns an app on an editor-like screen, with the icon's
// Options made by the test.
func iconModel(t *testing.T) (*AppModel, *fakeScreen) {
	t.Helper()
	was, wasItems := optionsFromIcon, optionsIconItems
	t.Cleanup(func() { optionsFromIcon, optionsIconItems = was, wasItems })
	optionsFromIcon = func(string) ScreenModel { return &fakeScreen{id: OptionsScreenID} }
	editor := &fakeScreen{id: "editor"}
	m := NewAppModel(context.Background(), config.AppConfig{}, "", "local", "", nil, editor)
	pump(t, m, tea.WindowSizeMsg{Width: 120, Height: 40})
	return m, editor
}

// TestOptionsIconToggles checks the icon opens Options over the current
// screen and spins while it is up; a second click does nothing, and Back
// closes it.
func TestOptionsIconToggles(t *testing.T) {
	m, editor := iconModel(t)
	pump(t, m, ShowOptionsMsg{})
	if s, ok := m.activeScreen.(*fakeScreen); !ok || s.id != OptionsScreenID || !slices.Contains(m.screenStack, ScreenModel(editor)) {
		t.Fatalf("active %v, stack %v; want Options over the editor", m.activeScreen, m.screenStack)
	}
	if m.iconOptions == nil || !m.iconOptionsShown {
		t.Error("the icon's Options isn't tracked once shown")
	}
	options := m.activeScreen
	pump(t, m, ShowOptionsMsg{})
	if m.activeScreen != options {
		t.Fatalf("active %v; want Options still up after a second click", m.activeScreen)
	}
	pump(t, m, NavigateBackMsg{})
	if m.activeScreen != ScreenModel(editor) {
		t.Errorf("active %v; want the editor back", m.activeScreen)
	}
	if m.iconOptions != nil {
		t.Error("the icon's Options is still tracked after it closed")
	}
}

// TestOptionsIconUnwinds checks the icon, from a screen Options opened,
// goes Back from it and on past Options to where the icon was clicked.
func TestOptionsIconUnwinds(t *testing.T) {
	m, editor := iconModel(t)
	pump(t, m, ShowOptionsMsg{})
	pump(t, m, NavigateMsg{Screen: &fakeScreen{id: "appearance"}})
	pump(t, m, ShowOptionsMsg{})
	if m.activeScreen != ScreenModel(editor) || len(m.screenStack) != 0 {
		t.Errorf("active %v, stack %v; want only the editor", m.activeScreen, m.screenStack)
	}
	if m.iconOptions != nil || m.iconUnwind != nil || m.iconUnwinding {
		t.Error("icon state left over after unwinding")
	}
}

// TestOptionsIconUnwindCanceled checks a canceled unsaved-changes prompt
// leaves the screen up, and a later Back goes only one screen.
func TestOptionsIconUnwindCanceled(t *testing.T) {
	m, _ := iconModel(t)
	pump(t, m, ShowOptionsMsg{})
	options := m.activeScreen
	// A prompt that never answers: the screen stays and the icon waits.
	appearance := &fakeScreen{id: "appearance", escape: func() tea.Msg { return nil }}
	pump(t, m, NavigateMsg{Screen: appearance})
	pump(t, m, ShowOptionsMsg{})
	if m.activeScreen != ScreenModel(appearance) || m.iconUnwind == nil {
		t.Fatalf("active %v; want Appearance waiting on its prompt", m.activeScreen)
	}
	// Input with no prompt up means it was canceled.
	pump(t, m, tea.KeyPressMsg{Code: 'x', Text: "x"})
	if m.iconUnwind != nil {
		t.Error("the canceled Back is still pending")
	}
	pump(t, m, NavigateBackMsg{})
	if m.activeScreen != options {
		t.Errorf("active %v; want Options after a plain Back", m.activeScreen)
	}
}

// TestOptionsIconMenuItemsDisabled checks the icon's right-click items are
// disabled while its Options is open.
func TestOptionsIconMenuItemsDisabled(t *testing.T) {
	m, _ := iconModel(t)
	optionsIconItems = func(string) []displayengine.MenuItem {
		return []displayengine.MenuItem{{Tag: "Appearance", Action: func() tea.Msg {
			return NavigateMsg{Screen: &fakeScreen{id: "appearance"}}
		}}}
	}
	items := m.optionsIconMenuItems()
	if len(items) != 3 || items[0].Label != "Options" || items[0].Indent != 0 ||
		items[1].Label != "Appearance" || items[1].Indent == 0 || !items[2].IsSeparator {
		t.Fatalf("items %+v; want Options, Appearance indented under it, then a separator", items)
	}
	if items[0].Disabled || items[1].Disabled {
		t.Error("an item is disabled with Options closed")
	}
	pump(t, m, ShowOptionsMsg{})
	if items := m.optionsIconMenuItems(); !items[0].Disabled || !items[1].Disabled {
		t.Error("an item is enabled with the icon's Options open")
	}
}

// TestOptionsIconMenuCurrentPage checks, outside the icon's chain, only the
// item for the page already showing is disabled.
func TestOptionsIconMenuCurrentPage(t *testing.T) {
	m, _ := iconModel(t)
	t.Cleanup(func() { delete(screenRegistry, "appearance") })
	RegisterScreen("appearance", nil, "Appearance", []string{"main", "options"})
	optionsIconItems = func(string) []displayengine.MenuItem {
		return []displayengine.MenuItem{
			{Tag: "Appearance", Action: func() tea.Msg { return nil }},
			{Tag: "Server", Action: func() tea.Msg { return nil }},
		}
	}
	pump(t, m, NavigateMsg{Screen: &fakeScreen{id: "appearance"}})
	items := m.optionsIconMenuItems()
	if items[0].Disabled || !items[1].Disabled || items[2].Disabled {
		t.Errorf("disabled Options %v, Appearance %v, Server %v; want only Appearance",
			items[0].Disabled, items[1].Disabled, items[2].Disabled)
	}

	pump(t, m, NavigateMsg{Screen: &fakeScreen{id: OptionsScreenID}})
	if items := m.optionsIconMenuItems(); !items[0].Disabled || items[1].Disabled {
		t.Errorf("disabled Options %v, Appearance %v on Options; want only Options",
			items[0].Disabled, items[1].Disabled)
	}
}

// TestConfigChangedReachesStack checks a config change reaches the screens
// under the top one, not only the top.
func TestConfigChangedReachesStack(t *testing.T) {
	m, editor := iconModel(t)
	pump(t, m, ShowOptionsMsg{})
	editor.got = nil
	m.Update(displayengine.ConfigChangedMsg{Config: config.AppConfig{}})
	for _, msg := range editor.got {
		if _, ok := msg.(displayengine.ConfigChangedMsg); ok {
			return
		}
	}
	t.Error("the editor under Options didn't get ConfigChangedMsg")
}

// TestOptionsIconResumePage checks a restart from the icon's Options, or a
// screen opened from it, resumes on the screen the icon was clicked from,
// keeping the editor's app.
func TestOptionsIconResumePage(t *testing.T) {
	t.Cleanup(func() { delete(screenRegistry, "options") })
	RegisterScreen("options", nil, "Options", []string{"main"})
	m, _ := iconModel(t)
	editor := &fakeEditor{fakeScreen{id: "tabbed_vars"}}
	pump(t, m, NavigateMsg{Screen: editor})
	check := func(when string, want ...string) {
		t.Helper()
		if got := m.navArgs(); !slices.Equal(got, want) {
			t.Errorf("%s: resumes with %q; want %q", when, got, want)
		}
	}
	check("on the editor", "--edit-app", "sonarr")
	pump(t, m, ShowOptionsMsg{})
	check("on the icon's Options", "--edit-app", "sonarr")
	pump(t, m, NavigateMsg{Screen: &fakeScreen{id: "appearance"}})
	check("on Appearance from the icon", "--edit-app", "sonarr")
	pump(t, m, ShowOptionsMsg{})
	check("back on the editor", "--edit-app", "sonarr")
	pump(t, m, NavigateMsg{Screen: &fakeScreen{id: "options"}})
	check("on Options opened normally", "--menu", "start-options")
}

// fakeEditor is a screen with arguments of its own to resume on it.
type fakeEditor struct{ fakeScreen }

func (s *fakeEditor) Update(tea.Msg) (tea.Model, tea.Cmd) { return s, nil }

func (*fakeEditor) NavArgs(bool) []string { return []string{"--edit-app", "sonarr"} }

// TestOptionsIconMenuSessionFlags checks the Current Session heading
// becomes a line carrying its label, and Flags stays on with the icon's
// Options open.
func TestOptionsIconMenuSessionFlags(t *testing.T) {
	m, _ := iconModel(t)
	optionsIconItems = func(string) []displayengine.MenuItem {
		return append([]displayengine.MenuItem{{Tag: "Appearance", Action: func() tea.Msg { return nil }}}, SessionFlagsItems()...)
	}
	items := m.optionsIconMenuItems()
	if len(items) != 5 || !items[2].IsSeparator || items[2].Label != "Current Session" ||
		items[3].Label != FlagsItemTag || items[3].SubLabel == "" || !items[4].IsSeparator {
		t.Fatalf("items %+v; want Options, Appearance, the Current Session line, Flags, a separator", items)
	}
	pump(t, m, ShowOptionsMsg{})
	items = m.optionsIconMenuItems()
	if !items[1].Disabled || items[3].Disabled {
		t.Errorf("disabled Appearance %v, Flags %v with the icon's Options open; want only Appearance",
			items[1].Disabled, items[3].Disabled)
	}

	// With the flags dialog open, showing or under another dialog, Flags is
	// off, and asking for the dialog again leaves it be.
	flags := NewFlagsToggleDialog(console.NewSessionFlags())
	m.dialog = flags
	if !m.optionsIconMenuItems()[3].Disabled {
		t.Error("Flags enabled with the flags dialog open")
	}

	// Over another dialog the screens are off, since they'd open behind it,
	// and Flags only opens the flags, not their dialog; over a task's output
	// box Flags stays whole, to change mid-run.
	m.iconOptions, m.dialog = nil, NewFlagsToggleDialog(console.NewSessionFlags()).outer
	if items := m.optionsIconMenuItems(); !items[0].Disabled || !items[1].Disabled || items[3].Disabled || items[3].Action != nil {
		t.Errorf("disabled Options %v, Appearance %v, Flags %v (dialog action %v) over a dialog; want the screens off, Flags without its dialog",
			items[0].Disabled, items[1].Disabled, items[3].Disabled, items[3].Action != nil)
	}
	m.dialog = NewProgramBoxModel("Task", "", "")
	if items := m.optionsIconMenuItems(); !items[1].Disabled || items[3].Disabled {
		t.Errorf("disabled Appearance %v, Flags %v over a task's output box; want only Appearance",
			items[1].Disabled, items[3].Disabled)
	}
	m.dialog = flags
	if _, cmd := m.Update(ShowGlobalFlagsMsg{}); cmd != nil || m.dialog != flags {
		t.Error("asking for the flags dialog again changed the open one")
	}
	m.dialogStack, m.dialog = []tea.Model{flags}, NewFlagsToggleDialog(console.NewSessionFlags()).outer
	if !m.optionsIconMenuItems()[3].Disabled {
		t.Error("Flags enabled with the flags dialog under another dialog")
	}
}
