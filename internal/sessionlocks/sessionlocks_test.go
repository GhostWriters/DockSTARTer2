package sessionlocks

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/paths"
	"DockSTARTer2/internal/version"
)

func newTestSessionManager(t *testing.T) *SessionManager {
	t.Helper()
	prevState, prevConfig := paths.StateHomeOverride, paths.ConfigHomeOverride
	dir := t.TempDir()
	paths.StateHomeOverride = filepath.Join(dir, "state")
	paths.ConfigHomeOverride = filepath.Join(dir, "config")
	m := &SessionManager{}
	t.Cleanup(func() {
		m.ReleaseEditLock()
		m.UnregisterProc()
		paths.StateHomeOverride = prevState
		paths.ConfigHomeOverride = prevConfig
	})
	return m
}

// needsUnixLocks skips a test that reads a file another handle has locked, which
// Windows refuses.
func needsUnixLocks(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Windows doesn't let a locked file be read")
	}
}

func acquire(t *testing.T, m *SessionManager, activity, source, session string) {
	t.Helper()
	if !m.AcquireEditLock("1.2.3.4", activity, source, "web", session) {
		t.Fatalf("%s didn't get the edit lock for %s", session, activity)
	}
}

func TestReleaseEditLockAsOnlyReleasesTheSessionsOwn(t *testing.T) {
	m := newTestSessionManager(t)
	m.ReleaseEditLockAs("a")
	if m.HoldEditLockLocal() {
		t.Fatal("releasing a lock nobody has took it")
	}

	acquire(t, m, "Editor", SourceMenu, "a")
	m.ReleaseEditLockAs("b")
	if !m.HoldEditLockLocal() {
		t.Fatal("another session ending released the lock")
	}
	m.ReleaseEditLockAs("a")
	if m.HoldEditLockLocal() {
		t.Fatal("the session ending didn't release its lock")
	}

	acquire(t, m, "Editor", SourceMenu, "a")
	m.ReleaseEditLock()
	if m.HoldEditLockLocal() {
		t.Fatal("ReleaseEditLock asks who has the lock")
	}
}

func TestEditLockKeepsOthersOut(t *testing.T) {
	m := newTestSessionManager(t)
	acquire(t, m, "Editor", SourceMenu, "a")
	if m.AcquireEditLock("1.2.3.4", "Editor", SourceMenu, "web", "b") {
		t.Error("another session of this process got the lock as well")
	}
	other := &SessionManager{}
	if other.AcquireEditLock("local", "-e", SourceCLI, "local", "c") {
		t.Error("another process got the lock as well")
	}
	if !other.IsEditLocked() {
		t.Error("another process doesn't see the lock")
	}
	m.ReleaseEditLock()
	if other.IsEditLocked() {
		t.Error("the lock is still there after its release")
	}
	acquire(t, other, "-e", SourceCLI, "c")
	other.ReleaseEditLock()
}

// TestEditLockHolds runs a command while a screen is open: the lock is the screen's
// again once the command ends, and reads as taken for the screens' items meanwhile.
func TestEditLockHolds(t *testing.T) {
	m := newTestSessionManager(t)
	acquire(t, m, "Editor", SourceMenu, "a")
	if !m.HoldEditLockAs("a") || m.HoldEditLockAs("b") {
		t.Fatal("the lock isn't the first session's")
	}

	acquire(t, m, "-c up", SourceConsole, "a")
	if m.HoldEditLockAs("a") {
		t.Error("the lock reads as only the screen's while a command runs")
	}
	if got := m.ReadEditInfo(); got.LockSource != SourceConsole || got.ConnType != "-c up" {
		t.Errorf("while a command runs, the lock is for %q (%s)", got.ConnType, got.LockSource)
	}

	// The session moving on to another screen doesn't hide what the lock is for.
	m.UpdateEditLockConnType("a", "Options")
	if got := m.ReadEditInfo().ConnType; got != "-c up" {
		t.Errorf("changing screens while a command runs has the lock for %q", got)
	}
	m.UpdateEditLockConnType("b", "Elsewhere")

	m.ReleaseEditHold("b", SourceConsole)
	m.ReleaseEditHold("a", SourceConsole)
	if got := m.ReadEditInfo(); got.LockSource != SourceMenu || got.ConnType != "Options" {
		t.Errorf("after the command, the lock is for %q (%s)", got.ConnType, got.LockSource)
	}
	m.ReleaseEditHold("a", SourceMenu)
	if m.HoldEditLockLocal() {
		t.Error("the lock is still held for nothing")
	}
	if got := m.ReadEditInfo(); got != (SessionInfo{}) {
		t.Errorf("a free lock is said to be held by %+v", got)
	}
}

func TestReadEditInfoOfAnotherProcess(t *testing.T) {
	needsUnixLocks(t)
	m := newTestSessionManager(t)
	acquire(t, m, "Editor", SourceMenu, "a")
	got := (&SessionManager{}).ReadEditInfo()
	if got.PID != os.Getpid() || got.ConnType != "Editor" || got.Transport != "web" || got.SessionID != "a" {
		t.Errorf("another process reads %+v", got)
	}
}

func TestStaleEditLockIsRemoved(t *testing.T) {
	m := newTestSessionManager(t)
	if err := writeTomlFile(editLockPath(), editLockRecord{PID: 1}); err != nil {
		t.Fatal(err)
	}
	m.RegisterProc("ds2", "v1", nil)
	if _, err := os.Stat(editLockPath()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the lock file of a killed process is still there: %v", err)
	}
}

func TestDisconnectNeverEndsThisProcess(t *testing.T) {
	m := newTestSessionManager(t)
	if err := m.Disconnect(context.Background(), true); err != nil {
		t.Errorf("with nobody editing: %v", err)
	}
	acquire(t, m, "Editor", SourceMenu, "a")
	if err := m.Disconnect(context.Background(), true); !errors.Is(err, ErrStillEditing) {
		t.Errorf("for this process's own session: %v", err)
	}
}

func TestProcRecords(t *testing.T) {
	needsUnixLocks(t)
	m := newTestSessionManager(t)
	if err := m.AcquireServer(1, 2); err == nil {
		t.Error("a process that isn't registered can be a server")
	}
	m.RegisterProc("/bin/ds2", "v1", []string{"--server", "start"})
	if len(m.ListProcInfos()) != 0 {
		t.Error("the caller's own process is listed")
	}
	if len(m.ListServerInfos()) != 0 {
		t.Error("a process that runs no server is listed as one")
	}
	if err := m.AcquireServer(40022, 40080); err != nil {
		t.Fatal(err)
	}
	want := []ServerInfo{{PID: os.Getpid(), Port: 40022, WebPort: 40080}}
	if got := m.ListServerInfos(); !slices.Equal(got, want) {
		t.Errorf("servers: %+v, want %+v", got, want)
	}

	// A record without a process behind it goes.
	stale := procPath(99999999)
	if err := writeTomlFile(stale, procRecord{PID: 99999999, IsServer: true}); err != nil {
		t.Fatal(err)
	}
	if got := m.ListServerInfos(); !slices.Equal(got, want) {
		t.Errorf("servers with a stale record: %+v, want %+v", got, want)
	}
	if _, err := os.Stat(stale); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the stale record is still there: %v", err)
	}

	m.ReleaseServer()
	if len(m.ListServerInfos()) != 0 {
		t.Error("a stopped server is still listed")
	}
}

func TestConnectedSessions(t *testing.T) {
	needsUnixLocks(t)
	m := newTestSessionManager(t)
	m.RegisterProc("/bin/ds2", "v1", nil)
	if err := m.AcquireServer(40022, 0); err != nil {
		t.Fatal(err)
	}
	id := m.RegisterSession("1.2.3.4", "SSH", "WezTerm/xterm-256color")
	want := []ConnectedSession{{ID: id, ClientIP: "1.2.3.4", ConnType: "SSH", Terminal: "WezTerm/xterm-256color", ServerPID: os.Getpid()}}
	if got := m.ListConnectedSessions(); !slices.Equal(got, want) {
		t.Errorf("sessions: %+v, want %+v", got, want)
	}

	if m.SessionDisconnectRequested(id) {
		t.Error("a session was asked to close before anyone did")
	}
	if err := m.RequestSessionDisconnect(id); err != nil {
		t.Fatal(err)
	}
	if got := m.ListConnectedSessions(); !slices.Equal(got, want) {
		t.Errorf("sessions with a request to one: %+v, want %+v", got, want)
	}
	if !m.SessionDisconnectRequested(id) {
		t.Error("the session doesn't see that it was asked to close")
	}
	if m.SessionDisconnectRequested(id) {
		t.Error("the session sees the same request again")
	}

	// The edit lock tells which terminal such a session is in.
	if !m.AcquireEditLock("1.2.3.4", "Editor", SourceMenu, "ssh", id) {
		t.Fatal("the session didn't get the edit lock")
	}
	if got := m.ReadEditInfo().Terminal; got != want[0].Terminal {
		t.Errorf("the edit lock's terminal is %q", got)
	}

	m.UnregisterSession(id)
	if got := m.ListConnectedSessions(); len(got) != 0 {
		t.Errorf("sessions after the last one left: %+v", got)
	}
}

func TestStopRequest(t *testing.T) {
	m := newTestSessionManager(t)
	if err := os.MkdirAll(paths.GetStateDir(), 0700); err != nil {
		t.Fatal(err)
	}
	if m.StopRequested() {
		t.Error("asked to stop before anyone did")
	}
	if err := m.RequestStop(os.Getpid()); err != nil {
		t.Fatal(err)
	}
	if !m.StopRequested() {
		t.Error("the request isn't seen")
	}
	if m.StopRequested() {
		t.Error("the same request is seen again")
	}
}

func TestInstalledVersion(t *testing.T) {
	m := newTestSessionManager(t)
	if got := m.ReadInstalledVersion("/bin/ds2"); got != "" {
		t.Errorf("before any: %q", got)
	}
	m.SeedInstalledVersion("/bin/ds2", "v1")
	if err := m.WriteInstalledVersion("/bin/ds2", "v2"); err != nil {
		t.Fatal(err)
	}
	m.SeedInstalledVersion("/bin/ds2", "v1")
	if got := m.ReadInstalledVersion("/bin/ds2"); got != "v2" {
		t.Errorf("seeding replaced a newer version: %q", got)
	}
	if got := m.ReadInstalledVersion("/usr/bin/ds2"); got != "" {
		t.Errorf("another program has the version %q", got)
	}
}

func TestWaitUntil(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	if !WaitUntil(ctx, time.Minute, func() bool { calls++; return calls == 2 }) {
		t.Error("it gave up although it was done")
	}
	if WaitUntil(ctx, time.Millisecond, func() bool { return false }) {
		t.Error("it says it's done after the time ran out")
	}
	cancel()
	if WaitUntil(ctx, time.Minute, func() bool { return false }) {
		t.Error("it says it's done after being canceled")
	}
}

// TestSessionTypes checks that every type of session a server gives its sessions has a
// name, and that those on a server can be disconnected.
func TestSessionTypes(t *testing.T) {
	for _, transport := range config.ConnTypes {
		if SessionLabel(transport) == SessionLabel("") {
			t.Errorf("%q sessions have no name", transport)
		}
		_, hint := EditLockDetail(SessionInfo{Session: "1.2.3.4", Transport: transport, ConnType: "Editor", LockSource: SourceMenu})
		if remote := transport != "local"; strings.Contains(hint, "--disconnect") != remote {
			t.Errorf("the hint for a %q session is %q", transport, hint)
		}
	}
}

func TestEditLockLines(t *testing.T) {
	if got := EditLockLines(SessionInfo{}, ""); len(got) != 0 {
		t.Errorf("for a free lock: %q", got)
	}
	info := SessionInfo{Session: "1.2.3.4", Transport: "web", ConnType: "-c {{|Up|}}", LockSource: SourceConsole, Terminal: "Edge"}
	got := strings.Join(EditLockLines(info, "Cannot do it."), "\n")
	for _, want := range []string{"Web Server session {{|IPAddress|}}1.2.3.4{{[-]}} ({{|RunningCommand|}}Edge{{[-]}})", "Cannot do it.", version.CommandName + " --disconnect"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q is missing in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "-c {{|Up|}}") {
		t.Errorf("what the user typed is read for styles in:\n%s", got)
	}
}

func TestFormatPorts(t *testing.T) {
	for _, tt := range []struct {
		ssh, web int
		want     string
	}{
		{0, 0, ""}, {40022, 0, "SSH port 40022"}, {0, 40080, "web port 40080"}, {40022, 40080, "SSH port 40022, web port 40080"},
	} {
		if got := FormatPorts(tt.ssh, tt.web); got != tt.want {
			t.Errorf("%d, %d: %q, want %q", tt.ssh, tt.web, got, tt.want)
		}
	}
}
