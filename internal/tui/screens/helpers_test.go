package screens

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/paths"
	"DockSTARTer2/internal/tui"
)

// TestMain has DS2 use folders in a new one, with a config file that only has the paths.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "ds2-screens")
	if err != nil {
		panic(err)
	}
	paths.ConfigHomeOverride, paths.StateHomeOverride = dir, dir
	paths.CacheDirOverride = filepath.Join(dir, "cache")
	paths.TemplatesDirOverride = filepath.Join(dir, "templates")
	file := paths.GetConfigFilePath()
	content := fmt.Sprintf("[paths]\nconfig_folder = '%s'\ncompose_folder = '%s'\n", dir, filepath.Join(dir, "compose"))
	if err = os.MkdirAll(filepath.Dir(file), 0o755); err == nil {
		err = os.WriteFile(file, []byte(content), 0o600)
	}
	if err != nil {
		panic(err)
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// cmdMsgs runs cmd and returns its messages, flattening batches and sequences; a command
// that waits longer than a button press gives none.
func cmdMsgs(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	ch := make(chan tea.Msg, 1)
	go func() { ch <- cmd() }()
	var msg tea.Msg
	select {
	case msg = <-ch:
	case <-time.After(150 * time.Millisecond):
		return nil
	}
	if msg == nil {
		return nil
	}
	// A sequence's message is an unexported list of commands.
	v := reflect.ValueOf(msg)
	if v.Kind() != reflect.Slice || v.Type().Elem() != reflect.TypeFor[tea.Cmd]() {
		return []tea.Msg{msg}
	}
	var out []tea.Msg
	for i := range v.Len() {
		out = append(out, cmdMsgs(v.Index(i).Interface().(tea.Cmd))...)
	}
	return out
}

// send gives s msgs, and what the commands it answers with send, as a session does. It
// returns the messages that are for the session.
func send(t *testing.T, s tea.Model, msgs ...tea.Msg) (out []tea.Msg) {
	t.Helper()
	for steps := 0; len(msgs) > 0; steps++ {
		if steps > 200 {
			t.Fatal("messages never settled")
		}
		msg := msgs[0]
		msgs = msgs[1:]
		var cmd tea.Cmd
		switch msg := msg.(type) {
		case displayengine.DoMsg:
			cmd = msg()
		case tui.ScreenMsg:
			_, cmd = s.Update(msg.Msg)
		case displayengine.ShowDialogMsg, displayengine.CloseDialogMsg, displayengine.ConfigChangedMsg, tui.ShowConfirmDialogMsg,
			tui.ShowPromptDialogMsg, tui.ShowChoiceDialogMsg, tui.ShowMessageDialogMsg, tui.NavigateMsg, tui.NavigateBackMsg,
			tui.ConfirmQuitMsg, tui.RestartMsg, tui.RefreshAppsListMsg:
			out = append(out, msg)
			continue
		default:
			_, cmd = s.Update(msg)
		}
		msgs = append(msgs, cmdMsgs(cmd)...)
	}
	return out
}

// do is send for what cmd sends.
func do(t *testing.T, s tea.Model, cmd tea.Cmd) []tea.Msg {
	t.Helper()
	return send(t, s, cmdMsgs(cmd)...)
}

// only returns the one message in msgs, which has to be a T.
func only[T tea.Msg](t *testing.T, msgs []tea.Msg) T {
	t.Helper()
	if len(msgs) == 1 {
		if msg, ok := msgs[0].(T); ok {
			return msg
		}
	}
	var want T
	t.Fatalf("got %T %v; want one %T", msgs, msgs, want)
	return want
}

// itemTagged returns the row of menu tagged tag.
func itemTagged(t *testing.T, menu *displayengine.MenuModel, tag string) displayengine.MenuItem {
	t.Helper()
	for _, it := range menu.GetItems() {
		if it.Tag == tag {
			return it
		}
	}
	t.Fatalf("no %q row", tag)
	return displayengine.MenuItem{}
}

// checkedTag returns the tag of the checked one of items.
func checkedTag(items []displayengine.MenuItem) string {
	for _, it := range items {
		if it.Checked {
			return it.Tag
		}
	}
	return ""
}

// testConfig returns the config that the tests have.
func testConfig() config.AppConfig { return config.LoadAppConfig() }
