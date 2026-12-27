package screens

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/sessionlocks"
	"DockSTARTer2/internal/tui"
)

// ServerOptionsScreen is the Server Settings page: how the SSH server and the web server are
// reached, and what's running and connected now. Changes are staged until they're applied.
type ServerOptionsScreen struct {
	sectionPage
	settingsMenu, statusMenu *displayengine.MenuModel

	staged, saved serverSettings

	status        serverStatus
	disconnecting string // the ID of a session that was asked to close
}

// serverSettings are the settings on the page.
type serverSettings struct {
	sshPort, webPort int
	auth             config.AuthConfig
}

func serverSettingsOf(c config.ServerConfig) serverSettings {
	s := serverSettings{sshPort: c.SSH.Port, webPort: c.Web.Port, auth: c.Auth}
	if s.auth.Mode == "" {
		s.auth.Mode = "none"
	}
	return s
}

// put sets them in c, leaving its other settings.
func (s serverSettings) put(c *config.ServerConfig) {
	c.SSH.Port, c.Web.Port, c.Auth = s.sshPort, s.webPort, s.auth
}

// serverStatus is what's running and connected.
type serverStatus struct {
	servers  []sessionlocks.ServerInfo
	sessions []sessionlocks.ConnectedSession
	own      string // the ID of the session with the page, if it's one of those
}

func readServerStatus() serverStatus {
	return serverStatus{
		servers:  sessionlocks.Sessions.ListServerInfos(),
		sessions: sessionlocks.Sessions.ListConnectedSessions(),
		own:      sessionlocks.Sessions.ReadEditInfo().SessionID, // the page has the edit lock
	}
}

// newServerOptionsScreen creates the Server Settings page. isRoot is set if there's no page
// to go back to, and noExit for one without an Exit button.
func newServerOptionsScreen(isRoot, noExit bool) *ServerOptionsScreen {
	settings := serverSettingsOf(config.LoadAppConfig().Server)
	s := &ServerOptionsScreen{
		sectionPage:  sectionPage{about: "Configure remote access to the menus: with an SSH client, and in a browser. A running server uses new settings once it's restarted."},
		settingsMenu: newSection("server_settings", "Configuration", "Setting"),
		statusMenu:   newSection("server_status", "Live Status", "Status"),
		staged:       settings,
		saved:        settings,
		status:       readServerStatus(),
	}
	s.settingsMenu.SetChangeMarks(true)
	s.settingsMenu.SetTitleChanged(s.HasUnsavedChanges)
	s.statusMenu.SetHelpPageText("The servers that are running, and the sessions connected to them.")

	s.outerMenu = stagedPage{
		id: "server_outer", title: "Server Settings", isRoot: isRoot, noExit: noExit,
		what: "server", resetHelp: "Discard the unsaved changes and revert to the saved settings.",
		apply: s.apply, reset: s.reset,
		changed: s.HasUnsavedChanges, resettable: s.HasUnsavedChanges,
	}.newMenu()
	s.outerMenu.AddContentSection(s.settingsMenu)
	s.outerMenu.AddContentSection(s.statusMenu)
	s.sync()
	setRows(s.statusMenu, s.statusItems())
	return s
}

func (s *ServerOptionsScreen) Init() tea.Cmd { return s.watchStatus() }

func (s *ServerOptionsScreen) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// What a row or button that was pressed does.
	if cmd := s.outerMenu.AbsorbMessage(msg); cmd != nil {
		return s, cmd
	}
	switch msg := msg.(type) {
	case serverStatus:
		s.showStatus(msg)
		return s, s.watchStatus()
	case displayengine.ConfigChangedMsg:
		s.takeOver(serverSettingsOf(msg.Config.Server), s.saved)
		return s, nil
	case tea.KeyPressMsg:
		if key.Matches(msg, displayengine.Keys.ResetSection, displayengine.Keys.ResetAll) {
			return s, s.pressReset(s.reset)
		}
	}
	_, cmd := s.outerMenu.Update(msg)
	return s, cmd
}

func (s *ServerOptionsScreen) IsMaximized() bool   { return s.outerMenu.IsMaximized() }
func (s *ServerOptionsScreen) MenuName() string    { return "server" }
func (s *ServerOptionsScreen) IsDestructive() bool { return true }

// MinHeight is enough for the page to be of use: the outer border's 2 rows, 5 for the
// settings, 4 for the status and 3 for the buttons.
func (s *ServerOptionsScreen) MinHeight() int { return 14 }

// HasUnsavedChanges reports whether there are unapplied changes.
func (s *ServerOptionsScreen) HasUnsavedChanges() bool { return s.staged != s.saved }

// sync has the page show the staged settings.
func (s *ServerOptionsScreen) sync() {
	setRows(s.settingsMenu, s.settingItems())
	s.outerMenu.ClearProcessingState()
}

// reset discards the unapplied changes.
func (s *ServerOptionsScreen) reset() tea.Cmd {
	s.staged = s.saved
	s.sync()
	return nil
}

// takeOver makes now the saved settings. What was staged since base stays staged.
func (s *ServerOptionsScreen) takeOver(now, base serverSettings) {
	s.staged = serverSettings{
		sshPort: changedOr(s.staged.sshPort, base.sshPort, now.sshPort),
		webPort: changedOr(s.staged.webPort, base.webPort, now.webPort),
		auth: config.AuthConfig{
			Mode:         changedOr(s.staged.auth.Mode, base.auth.Mode, now.auth.Mode),
			Password:     changedOr(s.staged.auth.Password, base.auth.Password, now.auth.Password),
			AuthKeysFile: changedOr(s.staged.auth.AuthKeysFile, base.auth.AuthKeysFile, now.auth.AuthKeysFile),
		},
	}
	s.saved = now
	s.sync()
}

// changedOr returns staged if it was changed from base, and now if it wasn't.
func changedOr[T comparable](staged, base, now T) T {
	if staged != base {
		return staged
	}
	return now
}

// ── Settings ─────────────────────────────────────────────────────────────────

// settingItems returns the rows of the settings.
func (s *ServerOptionsScreen) settingItems() []displayengine.MenuItem {
	password := notSet
	if s.staged.auth.Password != "" {
		password = "{{|Yes|}}set{{[-]}}"
	}
	// row returns a row whose action asks for its setting.
	row := func(tag, value, help string, changed bool, ask tea.Cmd) displayengine.MenuItem {
		return displayengine.MenuItem{Tag: tag, Desc: displayengine.InputValueMarkup(value), Help: help + " (Space to change)",
			Changed: changed, Action: ask, SpaceOnly: true, IsDestructive: true}
	}
	return []displayengine.MenuItem{
		row("SSH Port", strconv.Itoa(s.staged.sshPort), "TCP port the SSH server listens on. Set to 0 to disable.", s.staged.sshPort != s.saved.sshPort,
			s.askPort("SSH Port", "Enter the SSH server's port, or 0 to disable it", func(v *serverSettings) *int { return &v.sshPort })),
		row("Web Port", strconv.Itoa(s.staged.webPort), "TCP port the web server listens on. Set to 0 to disable.", s.staged.webPort != s.saved.webPort,
			s.askPort("Web Port", "Enter the web server's port, or 0 to disable it", func(v *serverSettings) *int { return &v.webPort })),
		tui.WithRadioPicker(displayengine.MenuItem{Tag: "Auth Mode", Desc: displayengine.DropdownValueMarkup(authModeName(s.staged.auth.Mode)),
			Help: "How to log in to the servers (Space for list)", Changed: s.staged.auth.Mode != s.saved.auth.Mode, IsDestructive: true}, s.authModePicker()),
		row("Password", password, "Password to log in with. Stored as a bcrypt hash.", s.staged.auth.Password != s.saved.auth.Password, s.askPassword()),
		row("Authorized Keys File", shortPath(s.staged.auth.AuthKeysFile), "Path to the authorized_keys file for public-key logins.",
			s.staged.auth.AuthKeysFile != s.saved.auth.AuthKeysFile, s.askKeysFile()),
	}
}

const notSet = "{{|TitleError|}}not set{{[-]}}"

// shortPath returns path for its row: the last 40 characters of it.
func shortPath(path string) string {
	if path == "" {
		return notSet
	}
	const longest = 40
	if chars := []rune(path); len(chars) > longest {
		path = "…" + string(chars[len(chars)-longest+1:])
	}
	return console.Literal(path)
}

// askPort returns a command that asks for one of the ports, the one that port gives.
func (s *ServerOptionsScreen) askPort(title, question string, port func(*serverSettings) *int) tea.Cmd {
	return s.ask(title, question, func() console.PromptValue {
		return console.PromptValue{Initial: strconv.Itoa(*port(&s.staged)), Saved: strconv.Itoa(*port(&s.saved))}
	}, func(answer string) tea.Cmd {
		n, err := strconv.Atoi(answer)
		if err != nil || n < 0 || n > 65535 {
			return showError("Invalid Port", "The port must be a number from 1 to 65535, or 0 to disable the server.")
		}
		*port(&s.staged) = n
		s.sync()
		return nil
	})
}

func (s *ServerOptionsScreen) askKeysFile() tea.Cmd {
	return s.ask("Authorized Keys File", "Enter the path to the authorized_keys file", func() console.PromptValue {
		return console.PromptValue{Initial: s.staged.auth.AuthKeysFile, Saved: s.saved.auth.AuthKeysFile}
	}, func(answer string) tea.Cmd {
		s.staged.auth.AuthKeysFile = answer
		s.sync()
		return nil
	})
}

// ask returns a command that asks for a setting, which is value now, and gives the answer to
// set.
func (s *ServerOptionsScreen) ask(title, question string, value func() console.PromptValue, set func(answer string) tea.Cmd) tea.Cmd {
	return displayengine.Do(func() tea.Cmd {
		prompt := tui.ShowPromptDialogMsg{Title: title, Question: question, Value: value(), OnResult: func(answer string, confirmed bool) tea.Cmd {
			if !confirmed {
				return nil
			}
			return set(strings.TrimSpace(answer))
		}}
		return func() tea.Msg { return prompt }
	})
}

// askPassword returns a command that asks for the password, of which only the hash is kept.
func (s *ServerOptionsScreen) askPassword() tea.Cmd {
	prompt := tui.ShowPromptDialogMsg{Title: "Server Password", Question: "Enter new password", Sensitive: true}
	prompt.OnResult = func(password string, confirmed bool) tea.Cmd {
		if !confirmed || password == "" {
			return nil
		}
		return func() tea.Msg { // it takes a moment
			hash, err := sessionlocks.HashPassword(password)
			if err != nil {
				return showError("Password Not Usable", console.Literal(err.Error()))()
			}
			return displayengine.DoMsg(func() tea.Cmd {
				s.staged.auth.Password = hash
				s.sync()
				return nil
			})
		}
	}
	return func() tea.Msg { return prompt }
}

// authModes are the ways to log in, in the order of the picker's rows.
var authModes = []struct{ value, name, label, help string }{
	{"none", "None (insecure)", "None {{|TitleError|}}(insecure — anyone can connect){{[-]}}", "No authentication — all connections are accepted. Only use on a trusted network."},
	{"password", "Password", "Password", "Log in with a password. Only its bcrypt hash is kept, in dockstarter2.toml."},
	{"pubkey", "Public Key", "Public Key", "Log in to the SSH server with a key listed in an authorized_keys file. The web server can't be used with this."},
}

// authModeName returns the name of the mode on the row. One that there isn't is from the
// settings file.
func authModeName(mode string) string {
	for _, m := range authModes {
		if m.value == mode {
			return m.name
		}
	}
	return "{{|TitleError|}}" + console.Literal(mode) + "{{[-]}}"
}

func (s *ServerOptionsScreen) authModePicker() tui.RadioPicker {
	return tui.RadioPicker{
		ID: "auth_mode_dropdown", Title: "Auth Mode", Subtitle: "Select authentication mode", Done: "Confirm the marked mode.",
		Saved: func() int {
			for i, m := range authModes {
				if m.value == s.saved.auth.Mode {
					return i
				}
			}
			return -1
		},
		Choices: func() tui.RadioChoices {
			var c tui.RadioChoices
			for _, m := range authModes {
				c.Add(displayengine.MenuItem{Tag: m.label, Help: m.help, Checked: m.value == s.staged.auth.Mode}, displayengine.Do(func() tea.Cmd {
					s.staged.auth.Mode = m.value
					s.sync()
					return nil
				}))
			}
			return c
		},
	}
}

// ── Apply ────────────────────────────────────────────────────────────────────

// apply saves the changes. If no server could start with the settings, it asks first.
func (s *ServerOptionsScreen) apply() tea.Cmd {
	if s.settingsMenu.AnyLocked() {
		return showError("Resource Busy", "Nothing was saved: another session is editing the configuration.")
	}
	settings := config.LoadAppConfig().Server
	s.staged.put(&settings)
	err := settings.Check()
	if err == nil || settings.SSH.Port == 0 && settings.Web.Port == 0 {
		return s.save()
	}
	return func() tea.Msg {
		return tui.ShowConfirmDialogMsg{
			Title:    "Server Can't Start",
			Question: "The server can't start with these settings:\n\n" + console.Literal(err.Error()) + "\n\nSave them anyway?",
			OnResult: func(yes bool) tea.Cmd {
				if !yes {
					return nil
				}
				return s.save()
			},
		}
	}
}

func (s *ServerOptionsScreen) save() tea.Cmd {
	staged := s.staged
	return func() tea.Msg {
		fresh, err := config.UpdateAppConfig(func(c *config.AppConfig) { staged.put(&c.Server) })
		return displayengine.DoMsg(func() tea.Cmd {
			if err != nil {
				return showError("Save Failed", "Could not save the server settings:\n\n"+console.Literal(err.Error()))
			}
			s.takeOver(serverSettingsOf(fresh.Server), staged)
			message := "Server settings saved."
			if len(s.status.servers) > 0 {
				message += " Restart the server for the changes to take effect."
			}
			return func() tea.Msg {
				return tui.ShowMessageDialogMsg{Title: "Settings Saved", Message: message, Type: tui.MessageSuccess}
			}
		})
	}
}

// ── Live status ──────────────────────────────────────────────────────────────

// watchStatus returns a command that reads the status in a moment, over and over for as long
// as the page is open.
func (s *ServerOptionsScreen) watchStatus() tea.Cmd {
	return tea.Tick(2*time.Second, func(time.Time) tea.Msg {
		return tui.ScreenMsg{Screen: s, Msg: readServerStatus()}
	})
}

func (s *ServerOptionsScreen) showStatus(status serverStatus) {
	if slices.Equal(status.servers, s.status.servers) && slices.Equal(status.sessions, s.status.sessions) {
		return
	}
	s.status = status
	setRows(s.statusMenu, s.statusItems())
}

// statusItems returns the rows of the servers and of the sessions connected to them.
func (s *ServerOptionsScreen) statusItems() []displayengine.MenuItem {
	servers := "{{|TitleError|}}Not running{{[-]}}"
	if n := len(s.status.servers); n > 0 {
		first := s.status.servers[0]
		servers = fmt.Sprintf("{{|Yes|}}Running{{[-]}} (PID %d, %s)", first.PID, sessionlocks.FormatPorts(first.Port, first.WebPort))
		if n > 1 {
			servers += fmt.Sprintf(" +%d more", n-1)
		}
	}
	items := []displayengine.MenuItem{{Tag: "Server", Desc: servers, Help: "The server that's running, if any"}}
	for _, cs := range s.status.sessions {
		desc := cs.FormatSession()
		switch cs.ID {
		case s.disconnecting:
			desc += " — disconnecting…"
		case s.status.own:
			desc += " — this session"
		}
		items = append(items, displayengine.MenuItem{
			Tag: cs.ConnType + " Session", Desc: desc, Help: "Connected to the server (Space to disconnect)",
			SpaceOnly: true, Action: s.askDisconnect(cs), ActivateLabel: "Disconnect…",
			Metadata: map[string]string{rowKey: cs.ID},
		})
	}
	if len(s.status.sessions) == 0 {
		items = append(items, displayengine.MenuItem{Tag: "Sessions", Desc: "None", Help: "The sessions connected to the server"})
	}
	return items
}

// askDisconnect returns a command that has a session closed, after a question.
func (s *ServerOptionsScreen) askDisconnect(cs sessionlocks.ConnectedSession) tea.Cmd {
	question := fmt.Sprintf("Disconnect the %s session from %s?\n\nWhat it hasn't saved is lost.", cs.ConnType, cs.FormatSession())
	if cs.ID == s.status.own {
		question = "This is the session you're using. Disconnect it?\n\nWhat it hasn't saved is lost."
	}
	return func() tea.Msg {
		return tui.ShowConfirmDialogMsg{Title: "Disconnect Session", Question: question, OnResult: func(yes bool) tea.Cmd {
			if !yes {
				return nil
			}
			s.disconnecting = cs.ID
			setRows(s.statusMenu, s.statusItems())
			return s.disconnect(cs.ID)
		}}
	}
}

func (s *ServerOptionsScreen) disconnect(id string) tea.Cmd {
	return func() tea.Msg {
		err := sessionlocks.Sessions.DisconnectSession(context.Background(), id)
		status := readServerStatus()
		return displayengine.DoMsg(func() tea.Cmd {
			s.disconnecting = ""
			s.status = status
			setRows(s.statusMenu, s.statusItems())
			if err != nil {
				return showError("Not Disconnected", "Could not disconnect the session: "+console.Literal(err.Error()))
			}
			return nil
		})
	}
}
