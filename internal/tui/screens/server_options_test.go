package screens

import (
	"strings"
	"testing"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/sessionlocks"
	"DockSTARTer2/internal/tui"
)

// serverPage returns the Server Settings page with these settings saved.
func serverPage(t *testing.T, saved serverSettings) *ServerOptionsScreen {
	t.Helper()
	if _, err := config.UpdateAppConfig(func(c *config.AppConfig) { saved.put(&c.Server) }); err != nil {
		t.Fatal(err)
	}
	return newServerOptionsScreen(false, false)
}

// serverRow returns the page's row of the setting tagged tag.
func serverRow(t *testing.T, s *ServerOptionsScreen, tag string) displayengine.MenuItem {
	t.Helper()
	return itemTagged(t, s.settingsMenu, tag)
}

func noAuth(sshPort, webPort int) serverSettings {
	return serverSettings{sshPort: sshPort, webPort: webPort, auth: config.AuthConfig{Mode: "none"}}
}

func TestServerPort(t *testing.T) {
	s := serverPage(t, noAuth(22, 8080))
	prompt := only[tui.ShowPromptDialogMsg](t, do(t, s, serverRow(t, s, "SSH Port").Action))
	if prompt.Value.Initial != "22" || prompt.Value.Saved != "22" {
		t.Errorf("the prompt starts with %+v; want 22", prompt.Value)
	}
	for _, answer := range []string{"70000", "-1", "", "ssh"} {
		if msg := only[tui.ShowMessageDialogMsg](t, do(t, s, prompt.OnResult(answer, true))); msg.Type != tui.MessageError {
			t.Errorf("%q: got a %v message; want an error", answer, msg.Type)
		}
	}
	do(t, s, prompt.OnResult("2222", false))
	if s.HasUnsavedChanges() {
		t.Error("a refused or canceled port was staged")
	}
	do(t, s, prompt.OnResult(" 0 ", true))
	if row := serverRow(t, s, "SSH Port"); s.staged.sshPort != 0 || !row.Changed || !strings.Contains(row.Desc, "0") {
		t.Errorf("after 0: port %d, row %+v; want 0, marked as changed", s.staged.sshPort, row)
	}
	if serverRow(t, s, "Web Port").Changed {
		t.Error("the other port is marked as changed")
	}

	do(t, s, displayengine.Do(s.reset))
	if s.HasUnsavedChanges() || serverRow(t, s, "SSH Port").Changed {
		t.Error("Reset leaves the change")
	}
}

func TestServerAuthMode(t *testing.T) {
	s := serverPage(t, noAuth(22, 0))
	picker := s.authModePicker()
	if n := len(picker.Choices().Items); n != len(authModes) || picker.Saved() != 0 {
		t.Fatalf("%d choices, saved %d; want %d and 0", n, picker.Saved(), len(authModes))
	}
	for i, m := range authModes {
		do(t, s, picker.Choices().Picks[i])
		if got := checkedTag(picker.Choices().Items); s.staged.auth.Mode != m.value || got != m.label {
			t.Errorf("picked %q: staged %q, marked %q", m.value, s.staged.auth.Mode, got)
		}
		if row := serverRow(t, s, "Auth Mode"); row.Changed != (i > 0) || !strings.Contains(row.Desc, m.name) {
			t.Errorf("picked %q: row %+v", m.value, row)
		}
	}

	unknown := noAuth(22, 0)
	unknown.auth.Mode = "both"
	s = serverPage(t, unknown)
	if row := serverRow(t, s, "Auth Mode"); !strings.Contains(row.Desc, "both") {
		t.Errorf("the row of an unknown mode is %q; want its name", row.Desc)
	}
	if got := s.authModePicker().Saved(); got != -1 {
		t.Errorf("an unknown mode counts as choice %d", got)
	}
}

func TestServerPassword(t *testing.T) {
	s := serverPage(t, noAuth(22, 0))
	prompt := only[tui.ShowPromptDialogMsg](t, do(t, s, serverRow(t, s, "Password").Action))
	if !prompt.Sensitive {
		t.Error("the password is shown while it's typed")
	}
	do(t, s, prompt.OnResult("", true))
	if s.HasUnsavedChanges() {
		t.Error("no password at all was staged")
	}
	msg := prompt.OnResult("made-up", true)() // takes longer than do waits
	send(t, s, msg)
	if hash := s.staged.auth.Password; !strings.HasPrefix(hash, "$2") {
		t.Errorf("staged %q; want a bcrypt hash", hash)
	}
	if row := serverRow(t, s, "Password"); !row.Changed || strings.Contains(row.Desc, "$2") {
		t.Errorf("row %+v; want it changed, without the hash", row)
	}
}

func TestServerApply(t *testing.T) {
	s := serverPage(t, noAuth(22, 0))
	s.staged.sshPort = 2200
	if msg := only[tui.ShowMessageDialogMsg](t, do(t, s, s.apply())); msg.Type != tui.MessageSuccess {
		t.Errorf("Apply gave %+v", msg)
	}
	if got := config.LoadAppConfig().Server.SSH.Port; got != 2200 || s.HasUnsavedChanges() {
		t.Errorf("saved port %d, still changed: %v", got, s.HasUnsavedChanges())
	}

	// The web server can't check keys, so no server would start.
	s.staged.auth.Mode, s.staged.webPort = "pubkey", 8080
	question := only[tui.ShowConfirmDialogMsg](t, do(t, s, s.apply()))
	do(t, s, question.OnResult(false))
	if got := config.LoadAppConfig().Server.Web.Port; got != 0 || !s.HasUnsavedChanges() {
		t.Errorf("after No: web port %d saved, changes left: %v", got, s.HasUnsavedChanges())
	}
	do(t, s, question.OnResult(true))
	if got := config.LoadAppConfig().Server.Web.Port; got != 8080 || s.HasUnsavedChanges() {
		t.Errorf("after Yes: web port %d saved, changes left: %v", got, s.HasUnsavedChanges())
	}

	// Both turned off is what one does to have no server.
	s.staged = noAuth(0, 0)
	only[tui.ShowMessageDialogMsg](t, do(t, s, s.apply()))
}

// Another session's changes are taken over, those staged here stay.
func TestServerTakesOver(t *testing.T) {
	s := serverPage(t, noAuth(22, 0))
	s.staged.sshPort = 2200
	conf := config.LoadAppConfig()
	conf.Server.SSH.Port, conf.Server.Web.Port = 23, 8080
	s.Update(displayengine.ConfigChangedMsg{Config: conf})
	if want := noAuth(2200, 8080); s.staged != want {
		t.Errorf("staged %+v; want %+v", s.staged, want)
	}
	if want := noAuth(23, 8080); s.saved != want {
		t.Errorf("saved %+v; want %+v", s.saved, want)
	}
}

func TestServerBackAsks(t *testing.T) {
	s := serverPage(t, noAuth(22, 0))
	only[tui.NavigateBackMsg](t, do(t, s, s.outerMenu.EscapeAction()))
	s.staged.sshPort = 23
	question := only[tui.ShowConfirmDialogMsg](t, do(t, s, s.outerMenu.EscapeAction()))
	if msgs := do(t, s, question.OnResult(false)); len(msgs) != 0 {
		t.Errorf("No gave %v; want to stay on the page", msgs)
	}
	only[tui.NavigateBackMsg](t, do(t, s, question.OnResult(true)))
}

func TestServerStatusRows(t *testing.T) {
	s := serverPage(t, noAuth(22, 0))
	itemTagged(t, s.statusMenu, "Sessions")
	s.showStatus(serverStatus{
		servers:  []sessionlocks.ServerInfo{{PID: 7, Port: 22}, {PID: 8, WebPort: 8080}},
		sessions: []sessionlocks.ConnectedSession{{ID: "a", ConnType: "SSH", ClientIP: "192.0.2.1"}, {ID: "b", ConnType: "Web", ClientIP: "192.0.2.2"}},
		own:      "b",
	})
	for tag, want := range map[string]string{"Server": "+1 more", "SSH Session": "192.0.2.1", "Web Session": "this session"} {
		if desc := itemTagged(t, s.statusMenu, tag).Desc; !strings.Contains(desc, want) {
			t.Errorf("%s: %q; want %q in it", tag, desc, want)
		}
	}
	question := only[tui.ShowConfirmDialogMsg](t, do(t, s, itemTagged(t, s.statusMenu, "Web Session").Action))
	if !strings.Contains(question.Question, "you're using") {
		t.Errorf("the question about the own session is %q", question.Question)
	}
	if question.OnResult(false) != nil || s.disconnecting != "" {
		t.Error("No disconnects")
	}
}
