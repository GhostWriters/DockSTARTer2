package serve

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	gossh "golang.org/x/crypto/ssh"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/sessionlocks"
	"DockSTARTer2/internal/tui"
)

// TestSessionEnviron checks that the menus learn who a client is from the server alone.
func TestSessionEnviron(t *testing.T) {
	fromClient := []string{"LANG=C", "TERM=dumb", "DS2_CONN_TYPE=local", "COLORTERM=truecolor", "DS2_CLIENT_IP=local", "DS2_SESSION_ID=x"}
	got := sessionEnviron(fromClient, "xterm-256color", "1.2.3.4", "id")
	want := []string{"LANG=C", "COLORTERM=truecolor", "DS2_CLIENT_IP=1.2.3.4", "DS2_SESSION_ID=id", "DS2_CONN_TYPE=ssh", "TERM=xterm-256color"}
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	if !slices.Contains(config.ConnTypes, "ssh") {
		t.Error("the settings know no sessions of the type that SSH ones have")
	}
}

func TestTerminalName(t *testing.T) {
	for _, tt := range []struct {
		environ []string
		want    string
	}{
		{nil, "xterm"},
		{[]string{"LANG=C", "TERM_PROGRAM="}, "xterm"},
		{[]string{"LANG=C", "TERM_PROGRAM=WezTerm"}, "WezTerm/xterm"},
	} {
		if got := terminalName(tt.environ, "xterm"); got != tt.want {
			t.Errorf("%q: %q, want %q", tt.environ, got, tt.want)
		}
	}
}

func TestFormatIP(t *testing.T) {
	for addr, want := range map[string]string{
		"":                  "unknown",
		"192.168.1.10:5432": "192.168.1.10",
		"[fe80::1]:22":      "fe80::1",
		"192.168.1.10":      "192.168.1.10",
	} {
		if got := formatIP(addr); got != want {
			t.Errorf("%q: %q, want %q", addr, got, want)
		}
	}
}

func TestInstanceLines(t *testing.T) {
	procs := []sessionlocks.ProcInfo{
		{PID: 30, ExePath: "/bin/ds2", Args: "-c {{|Up|}}", Terminal: "WezTerm/xterm"},
		{PID: 20, ExePath: "/bin/ds2", SSHClient: "5.6.7.8:1"},
		{PID: 40, ExePath: "/bin/ds2", IsServer: true, SSHPort: 40022, WebPort: 40080},
	}
	sessions := []sessionlocks.ConnectedSession{
		{ID: "a", ConnType: "SSH", ClientIP: "1.2.3.4", Terminal: "xterm", ServerPID: 40},
		{ID: "b", ConnType: "Web", ClientIP: "1.2.3.5", Terminal: "Edge", ServerPID: 40},
		{ID: "c", ConnType: "Web", ClientIP: "1.2.3.6", ServerPID: 41},
	}
	// position returns where in lines the first one with all of parts is.
	position := func(lines []string, parts ...string) int {
		return slices.IndexFunc(lines, func(line string) bool {
			return !slices.ContainsFunc(parts, func(part string) bool { return !strings.Contains(line, part) })
		})
	}

	edit := sessionlocks.SessionInfo{PID: 40, SessionID: "b", ConnType: "Editor", LockSource: sessionlocks.SourceMenu}
	lines := instanceLines(procs, sessions, edit)
	server, first, second := position(lines, "PID", "40", "40022", "40080"), position(lines, "PID", "20", "5.6.7.8"), position(lines, "PID", "30", "Local", "WezTerm")
	ssh, web := position(lines, "SSH:", "1.2.3.4", "xterm"), position(lines, "Web:", "1.2.3.5", "Edge")
	if !slices.IsSorted([]int{0, server, ssh, web, first, second}) || server < 1 {
		t.Errorf("the order is wrong:\n%s", strings.Join(lines, "\n"))
	}
	if position(lines, "Edit lock:", "Editor") != web+1 {
		t.Errorf("the edit lock isn't under the session that has it:\n%s", strings.Join(lines, "\n"))
	}
	if position(lines, "1.2.3.6") >= 0 {
		t.Errorf("another server's session is listed:\n%s", strings.Join(lines, "\n"))
	}
	if position(lines, "-c {{|Up|}}") >= 0 {
		t.Errorf("a command line is read for styles:\n%s", strings.Join(lines, "\n"))
	}

	edit = sessionlocks.SessionInfo{PID: 20, SessionID: "local-20", ConnType: "-e", LockSource: sessionlocks.SourceCLI}
	lines = instanceLines(procs, sessions, edit)
	if at := position(lines, "Edit lock:", "-e"); at != position(lines, "PID", "20")+2 {
		t.Errorf("the edit lock isn't under the instance that has it:\n%s", strings.Join(lines, "\n"))
	}
}

func TestAuthorizedKeysContains(t *testing.T) {
	newKey := func() gossh.PublicKey {
		public, _, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		key, err := gossh.NewPublicKey(public)
		if err != nil {
			t.Fatal(err)
		}
		return key
	}
	listed, other := newKey(), newKey()
	path := filepath.Join(t.TempDir(), "authorized_keys")
	if authorizedKeysContains(t.Context(), path, listed) {
		t.Error("a missing file has a key")
	}
	for _, tt := range []struct {
		options string
		want    bool
	}{
		{"", true},
		{"no-port-forwarding,no-X11-forwarding ", true},
		{`environment="FROM=x" `, true},
		{"no-pty ", false},
		{"no-port-forwarding,no-PTY ", false},
		{"restrict,pty ", false},
		{`from="10.0.0.0/8" `, false},
		{`command="echo a b" `, false},
		{"cert-authority ", false},
	} {
		text := "# mine\n\nnot a key\n" + tt.options + strings.TrimSpace(string(gossh.MarshalAuthorizedKey(listed))) + " me@home\n"
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		if got := authorizedKeysContains(t.Context(), path, listed); got != tt.want {
			t.Errorf("a key with the options %q: %v, want %v", tt.options, got, tt.want)
		}
		if authorizedKeysContains(t.Context(), path, other) {
			t.Errorf("a key that isn't listed is found (options %q)", tt.options)
		}
	}
}

func TestCheckPassword(t *testing.T) {
	hash, err := sessionlocks.HashPassword("right")
	if err != nil {
		t.Fatal(err)
	}
	if !checkPassword("right", hash) || checkPassword("wrong", hash) || checkPassword("", hash) || checkPassword("right", "right") {
		t.Error("only the password that was hashed may be right")
	}
}

func TestWindowSizes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		changes := make(chan [2]int)
		sizes := windowSizes(ctx, 80, 24, changes, func(c [2]int) (int, int) { return c[0], c[1] })
		if got := <-sizes; got != (tui.WindowSizeEvent{Width: 80, Height: 24}) {
			t.Errorf("the first size is %v", got)
		}
		changes <- [2]int{100, 30}
		if got := <-sizes; got != (tui.WindowSizeEvent{Width: 100, Height: 30}) {
			t.Errorf("the next size is %v", got)
		}
		cancel()
		if _, ok := <-sizes; ok {
			t.Error("there's another size after the session's end")
		}
	})
}

// TestCloseWhenAsked checks that a session closes with its server, and isn't closed again
// once it's over.
func TestCloseWhenAsked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server, stopServer := context.WithCancel(context.Background())
		session, endSession := context.WithCancel(context.Background())
		closed := 0
		done := make(chan struct{})
		go func() {
			closeWhenAsked(server, session, "id", "the session", func() { closed++ })
			close(done)
		}()
		time.Sleep(2 * time.Second)
		if closed != 0 {
			t.Error("the session was closed though nobody asked")
		}
		stopServer()
		<-done
		if closed != 1 {
			t.Error("the session stays open when its server stops")
		}

		endSession()
		closeWhenAsked(context.Background(), session, "id", "the session", func() { t.Error("a session that's over was closed") })
	})
}

func TestServerTLSDefault(t *testing.T) {
	// Nothing runs and no service is installed for this.
	if serverAlreadyInUse() {
		t.Skip("a web server is in use on this machine")
	}
	conf := config.DefaultConfig()
	before := conf.Server.Web.TLS
	applyServerTLSDefault(&conf, map[string]bool{})
	if conf.Server.Web.TLS != before {
		t.Errorf("a new install gets TLS %q, want %q", conf.Server.Web.TLS, before)
	}
}
