package sessionlocks

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gofrs/flock"
	"github.com/google/uuid"
	"github.com/pelletier/go-toml/v2"
	"golang.org/x/crypto/bcrypt"

	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/lockfile"
	"DockSTARTer2/internal/paths"
	"DockSTARTer2/internal/version"
)

// HashPassword returns a bcrypt hash of the plaintext password for storage
// in dockstarter2.toml. This is shared between the server and TUI via the
// sessionlocks package to avoid circular dependencies.
func HashPassword(plaintext string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(plaintext), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// What a session holds the edit lock for. An action run from a menu has a
// source of its own, "menu:<action>".
const (
	SourceMenu    = "menu"    // an open screen
	SourceCLI     = "cli"     // a command from the command line
	SourceConsole = "console" // a command from the console panel
)

// SessionManager tracks this process's hold on the edit lock and its
// registration, and reads the files other running instances leave in the state
// directory. It does nothing on disk until it is used.
type SessionManager struct {
	mu         sync.Mutex
	editFlock  *flock.Flock   // held while a session of this process has the edit lock
	editRecord editLockRecord // what the lock file says
	editHolds  []editHold     // what the session holds the lock for, the latest last
	procFlock  *flock.Flock   // shared lock held on this process's record while it runs
	proc       procRecord     // what the record says
}

// Sessions is the global session manager instance.
var Sessions = &SessionManager{}

// editHold is one thing a session holds the edit lock for.
type editHold struct {
	source   string // SourceMenu, SourceCLI, SourceConsole or "menu:<action>"
	activity string // the screen's title or the command
}

// SessionInfo holds the details read from a session lock file.
type SessionInfo struct {
	PID        int
	ClientIP   string
	ConnType   string
	LockSource string
	Session    string
	SessionID  string // the key the session took the lock with
	Transport  string
	Terminal   string
}

// ServerInfo holds details about a running server daemon instance.
type ServerInfo struct {
	PID     int
	Port    int
	WebPort int
}

// editLockRecord is the TOML structure stored in edit.lock.
type editLockRecord struct {
	PID        int    `toml:"pid"`
	ClientIP   string `toml:"client_ip"`
	ConnType   string `toml:"conn_type"`
	LockSource string `toml:"lock_source"`
	Session    string `toml:"session"`
	SessionID  string `toml:"session_id"`
	Transport  string `toml:"transport"`
	Terminal   string `toml:"terminal"`
}

// sessionRecord is the TOML structure stored in each session file.
type sessionRecord struct {
	ClientIP  string `toml:"client_ip"`
	ConnType  string `toml:"conn_type"`
	Terminal  string `toml:"terminal"`
	ServerPID int    `toml:"server_pid"`
}

func editLockPath() string { return filepath.Join(paths.GetLocksDir(), "edit.lock") }

// procsDir holds one record per running instance.
func procsDir() string { return filepath.Join(paths.GetLocksDir(), "procs") }

// versionsDir holds one file per executable path. They are kept.
func versionsDir() string { return filepath.Join(paths.GetLocksDir(), "versions") }

// sessionsDir holds one record per connected SSH or web session.
func sessionsDir() string { return filepath.Join(paths.GetLocksDir(), "sessions") }

func writeTomlFile(path string, v any) (retErr error) {
	defer func() {
		if rec := recover(); rec != nil {
			retErr = fmt.Errorf("panic writing toml file: %v", rec)
		}
	}()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	data, err := toml.Marshal(v)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

// isCurrentFile reports whether f, which is locked, is still the file at its
// path. Its last holder may have removed it in the meantime, and a lock on a
// removed file keeps nobody out.
func isCurrentFile(f *flock.Flock) bool {
	held, err := f.Stat()
	if err != nil {
		return false
	}
	current, err := os.Stat(f.Path())
	return err == nil && os.SameFile(held, current)
}

// lockExclusive takes an exclusive lock on the file at path, creating it if
// needed. ok is false when it is locked already.
func lockExclusive(path string) (f *flock.Flock, ok bool, err error) {
	f = flock.New(path)
	locked, err := f.TryLock()
	if err != nil || !locked {
		return nil, false, err
	}
	if !isCurrentFile(f) {
		_ = f.Unlock()
		return nil, false, nil
	}
	return f, true, nil
}

// lockShared takes a shared lock on the file at path, creating it if needed. A
// process checking the file has it locked for a moment, so it tries for a
// second. It returns nil if that doesn't help.
func lockShared(path string) *flock.Flock {
	for range 100 {
		f := flock.New(path)
		if locked, err := f.TryRLock(); err == nil && locked {
			if isCurrentFile(f) {
				return f
			}
			_ = f.Unlock()
		}
		time.Sleep(10 * time.Millisecond)
	}
	return nil
}

// localAddress is where a process's own user is: "" at the machine itself, or
// the address and port they are logged in from over SSH.
func localAddress() string {
	parts := strings.Fields(os.Getenv("SSH_CONNECTION"))
	switch len(parts) {
	case 0:
		return ""
	case 1:
		return parts[0]
	default:
		return parts[0] + ":" + parts[1]
	}
}

// ownTerminal is the terminal this process runs in. The question goes through
// the terminal itself, so it is asked once, before a TUI reads from it.
var ownTerminal = sync.OnceValues(detectTerminal)

func terminalName() string {
	name, _ := ownTerminal()
	return name
}

// BehindConPTY reports whether this process's terminal is reached through Windows'
// ConPTY, as with ssh.exe. That draws the text again itself, without knowing of
// images, which the terminal around it then shows in the wrong place.
func BehindConPTY() bool {
	_, conPTY := ownTerminal()
	return conPTY
}

// joinTerminal adds TERM to a terminal's name, or returns it alone if there is
// no name.
func joinTerminal(name string) string {
	termEnv := os.Getenv("TERM")
	if name == "" || termEnv == "" {
		return name + termEnv
	}
	return name + "/" + termEnv
}

// ErrStillEditing is returned by Disconnect when the session kept the edit lock.
var ErrStillEditing = errors.New("the editing session did not close")

// Disconnect closes the session holding the edit lock. One connected to a
// server is asked to close and given 10 seconds. force ends the process of one
// that didn't close, or that runs in a terminal; for a server that is every
// session it has. This process is never ended.
func (m *SessionManager) Disconnect(ctx context.Context, force bool) error {
	info := m.ReadEditInfo()
	if info.PID == 0 {
		return nil
	}
	released := func() bool {
		now := m.ReadEditInfo()
		return now.PID != info.PID || now.SessionID != info.SessionID
	}

	if id := m.editingSession(info); id != "" {
		if err := m.RequestSessionDisconnect(id); err != nil {
			return err
		}
		defer m.ClearSessionDisconnectRequest(id)
		if WaitUntil(ctx, 10*time.Second, released) {
			return nil
		}
	}
	if !force || info.PID == os.Getpid() {
		return ErrStillEditing
	}

	proc, err := os.FindProcess(info.PID)
	if err != nil {
		return err
	}
	if err := signalProcess(proc); err != nil {
		return err
	}
	if !WaitUntil(ctx, 5*time.Second, released) {
		return ErrStillEditing
	}
	return nil
}

// editingSession returns the ID of the connected session that info describes,
// or "" if it isn't one.
func (m *SessionManager) editingSession(info SessionInfo) string {
	for _, cs := range m.ListConnectedSessions() {
		if cs.ID == info.SessionID {
			return cs.ID
		}
	}
	return ""
}

// WaitUntil polls done until it reports true, for at most timeout, and reports
// whether it did. Other processes answer requests this way: by removing a file.
func WaitUntil(ctx context.Context, timeout time.Duration, done func() bool) bool {
	deadline := time.After(timeout)
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for !done() {
		select {
		case <-ctx.Done():
			return false
		case <-deadline:
			return done()
		case <-ticker.C:
		}
	}
	return true
}

// IsEditLocked reports whether any session, in this process or another, holds
// the edit lock.
func (m *SessionManager) IsEditLocked() bool {
	return m.HoldEditLockLocal() || lockfile.IsLocked(editLockPath())
}

// HoldEditLockLocal reports whether this process holds the edit lock,
// regardless of which of its sessions acquired it. Correct for
// restart-safety checks; use HoldEditLockAs to check a specific session.
func (m *SessionManager) HoldEditLockLocal() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.editFlock != nil
}

// HoldEditLockAs reports whether the given session holds the edit lock for
// plain navigation (SourceMenu) and nothing else. Use this (not
// HoldEditLockLocal) to decide whether the lock reads as "held by others" for
// a session's destructive menu items: a different session's lock always counts
// as others, and so does the owning session's own lock while a command runs --
// an in-progress operation should still block other destructive items in the
// same session.
func (m *SessionManager) HoldEditLockAs(sessionKey string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.heldByLocked(sessionKey) &&
		!slices.ContainsFunc(m.editHolds, func(h editHold) bool { return h.source != SourceMenu })
}

// heldByLocked is the single definition of "does session sessionKey hold the
// edit lock". A server daemon serves many sessions from one process, so the
// process holding it isn't enough. Caller must already hold m.mu.
func (m *SessionManager) heldByLocked(sessionKey string) bool {
	return m.editFlock != nil && m.editRecord.SessionID == sessionKey
}

// AcquireEditLock takes the edit lock for sessionKey, which identifies the
// calling session or standalone process, and records who holds it and what for
// (lockSource, and the screen or command in connType). A session that holds
// the lock already holds it for this as well; see ReleaseEditHold.
func (m *SessionManager) AcquireEditLock(clientIP, connType, lockSource, transport, sessionKey string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	// A process checking the lock has it for a moment, so try again.
	for i := range 3 {
		if i > 0 {
			m.mu.Unlock()
			time.Sleep(150 * time.Millisecond)
			m.mu.Lock()
		}

		if m.editFlock != nil {
			if !m.heldByLocked(sessionKey) {
				return false
			}
			m.addHoldLocked(lockSource, connType)
			return true
		}

		_ = os.MkdirAll(paths.GetLocksDir(), 0700)
		f, ok, err := lockExclusive(editLockPath())
		if ok {
			m.editFlock = f
			m.editRecord = m.newEditRecord(clientIP, transport, sessionKey)
			m.addHoldLocked(lockSource, connType)
			return true
		}
		if errors.Is(err, fs.ErrPermission) {
			// Left by a run as another user, such as root.
			_ = os.Remove(editLockPath())
		}
	}

	return false
}

// newEditRecord describes the session taking the edit lock.
func (m *SessionManager) newEditRecord(clientIP, transport, sessionKey string) editLockRecord {
	r := editLockRecord{
		PID:       os.Getpid(),
		ClientIP:  clientIP,
		Session:   clientIP,
		SessionID: sessionKey,
		Transport: transport,
		Terminal:  terminalName(),
	}
	if clientIP == "" || clientIP == "local" {
		r.Session = localAddress()
		if r.Session == "" {
			r.Session = "local"
		}
		return r
	}
	for _, cs := range m.ListConnectedSessions() {
		if cs.ID == sessionKey {
			r.Terminal = cs.Terminal
		}
	}
	return r
}

// addHoldLocked makes source the latest thing the lock is held for. Caller
// must already hold m.mu.
func (m *SessionManager) addHoldLocked(source, activity string) {
	m.dropHoldLocked(source)
	m.editHolds = append(m.editHolds, editHold{source: source, activity: activity})
	m.writeEditRecordLocked()
}

func (m *SessionManager) dropHoldLocked(source string) {
	m.editHolds = slices.DeleteFunc(m.editHolds, func(h editHold) bool { return h.source == source })
}

// writeEditRecordLocked writes the lock file, which is also what tells every
// session that the lock changed. Caller must already hold m.mu.
func (m *SessionManager) writeEditRecordLocked() {
	latest := m.editHolds[len(m.editHolds)-1]
	m.editRecord.ConnType, m.editRecord.LockSource = latest.activity, latest.source
	_ = writeTomlFile(editLockPath(), m.editRecord)
}

// UpdateEditLockConnType records which screen the session holding the edit
// lock is on. It does nothing for a session that doesn't hold it for a screen.
func (m *SessionManager) UpdateEditLockConnType(sessionKey, connType string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.heldByLocked(sessionKey) {
		return
	}
	i := slices.IndexFunc(m.editHolds, func(h editHold) bool { return h.source == SourceMenu })
	if i < 0 || m.editHolds[i].activity == connType {
		return
	}
	m.editHolds[i].activity = connType
	m.writeEditRecordLocked()
}

// ReleaseEditHold ends what sessionKey held the edit lock for as lockSource.
// The lock itself is released once the session holds it for nothing else, so a
// command run while an edit screen is open doesn't take the screen's lock away.
func (m *SessionManager) ReleaseEditHold(sessionKey, lockSource string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.heldByLocked(sessionKey) {
		return
	}
	m.dropHoldLocked(lockSource)
	if len(m.editHolds) == 0 {
		m.releaseEditLockLocked()
		return
	}
	m.writeEditRecordLocked()
}

// ReleaseEditLock unconditionally releases the edit lock regardless of which
// session (if any) holds it. Correct only for whole-process shutdown (see
// Shutdown/EmergencyShutdown in internal/tui), where every session is ending
// together and there's no "someone else's lock" to protect. A single
// session's own end-of-life cleanup must use ReleaseEditLockAs instead -- a
// server daemon serves many sessions from one process, and an unconditional
// release there would clear a lock a *different*, still-running session
// legitimately holds.
func (m *SessionManager) ReleaseEditLock() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.releaseEditLockLocked()
}

// ReleaseEditLockAs releases the edit lock, whatever it is held for, only if
// sessionKey is the session currently holding it -- a no-op otherwise,
// including when no lock is held at all. Use this for a single session's own
// cleanup (see ReleaseEditLock's doc comment for why the unconditional form is
// wrong there).
func (m *SessionManager) ReleaseEditLockAs(sessionKey string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.heldByLocked(sessionKey) {
		m.releaseEditLockLocked()
	}
}

// releaseEditLockLocked is ReleaseEditLock's actual body. Caller must already
// hold m.mu.
func (m *SessionManager) releaseEditLockLocked() {
	if m.editFlock == nil {
		return
	}
	removeLocked(m.editFlock)
	m.editFlock, m.editRecord, m.editHolds = nil, editLockRecord{}, nil
}

// removeStaleEditLock removes an edit lock file nobody holds, left behind by a
// process that was killed.
func removeStaleEditLock() {
	if _, err := os.Stat(editLockPath()); err != nil {
		return
	}
	if f, ok, _ := lockExclusive(editLockPath()); ok {
		removeLocked(f)
	}
}

// ReadEditInfo describes the session holding the edit lock. It is empty when
// nobody does.
func (m *SessionManager) ReadEditInfo() SessionInfo {
	m.mu.Lock()
	own := m.editRecord
	m.mu.Unlock()
	if own.PID != 0 {
		return SessionInfo(own)
	}

	// The holder writes the file after locking it, and again as it moves on, so
	// an incomplete one is read again.
	for range 5 {
		if !m.IsEditLocked() {
			break
		}
		var r editLockRecord
		if data, err := os.ReadFile(editLockPath()); err == nil && toml.Unmarshal(data, &r) == nil && r.PID != 0 {
			return SessionInfo(r)
		}
		time.Sleep(20 * time.Millisecond)
	}
	return SessionInfo{}
}

// FormatSession names the session by where it's from and its terminal, as styled text.
func (info SessionInfo) FormatSession() string { return formatSession(info.Session, info.Terminal) }

// FormatSession names the session by where it's from and its terminal, as styled text.
func (cs ConnectedSession) FormatSession() string { return formatSession(cs.ClientIP, cs.Terminal) }

func formatSession(address, terminal string) string {
	s := "{{|IPAddress|}}" + address + "{{[-]}}"
	if terminal != "" {
		s += " ({{|RunningCommand|}}" + console.Literal(terminal) + "{{[-]}})"
	}
	return s
}

// procRecord is the TOML structure stored in each proc file.
type procRecord struct {
	PID       int    `toml:"pid"`
	ExePath   string `toml:"exe"`
	Version   string `toml:"version"`
	Args      string `toml:"args"`
	SSHClient string `toml:"ssh_client"`
	ConnInfo  string `toml:"conn_info"`
	Terminal  string `toml:"terminal"`
	IsServer  bool   `toml:"is_server,omitempty"`
	SSHPort   int    `toml:"ssh_port,omitempty"`
	WebPort   int    `toml:"web_port,omitempty"`
}

func procPath(pid int) string {
	return filepath.Join(procsDir(), strconv.Itoa(pid)+".toml")
}

// liveProcs returns the record of every running instance, this one included. A
// running instance has a shared lock on its record, so one that can be locked
// was left behind and is removed.
func liveProcs() []procRecord {
	entries, err := os.ReadDir(procsDir())
	if err != nil {
		return nil
	}
	var procs []procRecord
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".toml" {
			continue
		}
		path := filepath.Join(procsDir(), e.Name())
		if f, ok, _ := lockExclusive(path); ok {
			removeLocked(f)
			continue
		}
		var r procRecord
		if data, err := os.ReadFile(path); err == nil && toml.Unmarshal(data, &r) == nil && r.PID != 0 {
			procs = append(procs, r)
		}
	}
	return procs
}

// RegisterProc writes a TOML registration file for the current process under
// procs/, and clears away an edit lock left behind by a killed one. rawArgs is
// the true, full invocation (main.go's originalArgs, captured before any
// hidden-flag stripping) rather than the live os.Args -- a hidden flag like
// --non-interactive is stripped from os.Args at startup so cmd.Parse never
// sees it, which would otherwise make this "how was this process launched"
// record misleadingly incomplete.
func (m *SessionManager) RegisterProc(exePath, currentVersion string, rawArgs []string) {
	_ = os.MkdirAll(procsDir(), 0700)
	removeStaleEditLock()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.proc = procRecord{
		PID:       os.Getpid(),
		ExePath:   exePath,
		Version:   currentVersion,
		Args:      strings.Join(rawArgs, " "),
		SSHClient: localAddress(),
		Terminal:  terminalName(),
	}
	_ = m.saveProcLocked()
}

// updateProc changes this process's record.
func (m *SessionManager) updateProc(change func(*procRecord)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.proc.PID == 0 {
		return errors.New("this process is not registered")
	}
	change(&m.proc)
	return m.saveProcLocked()
}

// AcquireServer marks the current process as a server daemon in its proc toml,
// recording the SSH and web ports. Multiple server instances are supported.
func (m *SessionManager) AcquireServer(sshPort, webPort int) error {
	// One left for an earlier process with the same PID isn't for this server.
	m.ClearStopRequest(os.Getpid())
	return m.updateProc(func(r *procRecord) {
		r.IsServer, r.SSHPort, r.WebPort = true, sshPort, webPort
	})
}

// ReleaseServer clears the server flag from the current process's proc toml.
// The proc file itself is removed by UnregisterProc on process exit.
func (m *SessionManager) ReleaseServer() {
	_ = m.updateProc(func(r *procRecord) {
		r.IsServer, r.SSHPort, r.WebPort = false, 0, 0
	})
}

// UpdateProcConnInfo updates the ConnInfo field in the current process's proc file.
func (m *SessionManager) UpdateProcConnInfo(connInfo string) {
	_ = m.updateProc(func(r *procRecord) { r.ConnInfo = connInfo })
}

// UnregisterProc removes the current process's registration file.
func (m *SessionManager) UnregisterProc() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.procFlock != nil {
		removeLocked(m.procFlock)
	}
	m.procFlock, m.proc = nil, procRecord{}
}

// ConnectedSession holds information about an active SSH or web connection.
type ConnectedSession struct {
	ID        string // unique session identifier (filename)
	ClientIP  string
	ConnType  string // "SSH" or "Web"
	Terminal  string // terminal or browser identifier
	ServerPID int    // PID of the server process that owns this session
}

// RegisterSession writes a session file for an active incoming connection.
// Returns the session ID to pass to UnregisterSession on disconnect. This ID
// also becomes the session's edit-lock identity (see AcquireEditLock's
// re-entry check), so it must be collision-proof -- a random UUID rather than
// a PID+timestamp composite, which could theoretically collide if two
// connections register at the same clock tick.
// terminal is a human-readable identifier: for SSH it's e.g. "WezTerm/xterm-256color",
// for web it's a simplified browser name from the User-Agent.
func (m *SessionManager) RegisterSession(clientIP, connType, terminal string) string {
	id := uuid.NewString()
	_ = os.MkdirAll(sessionsDir(), 0700)
	// Renamed into place, so ListConnectedSessions never finds half a record.
	tmp := filepath.Join(paths.GetLocksDir(), "session."+id)
	err := writeTomlFile(tmp, sessionRecord{
		ClientIP:  clientIP,
		ConnType:  connType,
		Terminal:  terminal,
		ServerPID: os.Getpid(),
	})
	if err == nil {
		err = os.Rename(tmp, filepath.Join(sessionsDir(), id))
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return id
}

// UnregisterSession removes the session file for a disconnecting client.
func (m *SessionManager) UnregisterSession(id string) {
	_ = os.Remove(filepath.Join(sessionsDir(), id))
	m.ClearSessionDisconnectRequest(id)
}

// ListConnectedSessions returns all active connected sessions.
// Stale files (whose server process is dead) are removed.
func (m *SessionManager) ListConnectedSessions() []ConnectedSession {
	entries, err := os.ReadDir(sessionsDir())
	if err != nil {
		return nil
	}
	// Build a set of running server PIDs for fast lookup.
	runningServers := make(map[int]bool)
	for _, s := range m.ListServerInfos() {
		runningServers[s.PID] = true
	}
	var sessions []ConnectedSession
	for _, e := range entries {
		path := filepath.Join(sessionsDir(), e.Name())
		if id, ok := strings.CutPrefix(e.Name(), disconnectPrefix); ok {
			// Not a session but a request to one, stale once the session is gone.
			if _, err := os.Stat(filepath.Join(sessionsDir(), id)); errors.Is(err, fs.ErrNotExist) {
				_ = os.Remove(path)
			}
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var r sessionRecord
		if err := toml.Unmarshal(data, &r); err != nil || !runningServers[r.ServerPID] {
			_ = os.Remove(path)
			continue
		}
		sessions = append(sessions, ConnectedSession{
			ID:        e.Name(),
			ConnType:  r.ConnType,
			ClientIP:  r.ClientIP,
			Terminal:  r.Terminal,
			ServerPID: r.ServerPID,
		})
	}
	return sessions
}

// disconnectPrefix starts the name of a request for a session to disconnect,
// beside the session's own file.
const disconnectPrefix = "disconnect."

func sessionDisconnectPath(id string) string {
	return filepath.Join(sessionsDir(), disconnectPrefix+id)
}

// RequestSessionDisconnect asks the connected session with the given ID to
// close. The server it is connected to picks the request up.
func (m *SessionManager) RequestSessionDisconnect(id string) error {
	_ = os.MkdirAll(sessionsDir(), 0700)
	return os.WriteFile(sessionDisconnectPath(id), nil, 0644)
}

// ClearSessionDisconnectRequest takes back RequestSessionDisconnect.
func (m *SessionManager) ClearSessionDisconnectRequest(id string) {
	_ = os.Remove(sessionDisconnectPath(id))
}

// DisconnectSession asks a connected session to close, and waits up to 10 seconds until it
// has.
func (m *SessionManager) DisconnectSession(ctx context.Context, id string) error {
	if err := m.RequestSessionDisconnect(id); err != nil {
		return err
	}
	defer m.ClearSessionDisconnectRequest(id)
	closed := WaitUntil(ctx, 10*time.Second, func() bool {
		return !slices.ContainsFunc(m.ListConnectedSessions(), func(cs ConnectedSession) bool { return cs.ID == id })
	})
	if !closed {
		return errors.New("the session did not close")
	}
	return nil
}

// SessionDisconnectRequested reports whether the session has been asked to
// close, once per request.
func (m *SessionManager) SessionDisconnectRequested(id string) bool {
	return os.Remove(sessionDisconnectPath(id)) == nil
}

// ProcInfo holds information about a registered running instance.
type ProcInfo struct {
	PID       int
	ExePath   string
	Version   string
	Args      string
	SSHClient string // client IP if this process was started over SSH, else ""
	ConnInfo  string // additional connection info (e.g. "SSH:40022 Web:40080" for server)
	Terminal  string // terminal identifier e.g. "WezTerm/xterm-256color"
	IsServer  bool
	SSHPort   int
	WebPort   int
}

// ListProcInfos returns info for all live registered processes, excluding the
// caller.
func (m *SessionManager) ListProcInfos() []ProcInfo {
	var infos []ProcInfo
	for _, r := range liveProcs() {
		if r.PID != os.Getpid() {
			infos = append(infos, ProcInfo(r))
		}
	}
	return infos
}

// ListServerInfos returns ServerInfo for all live server daemon instances.
func (m *SessionManager) ListServerInfos() []ServerInfo {
	var servers []ServerInfo
	for _, r := range liveProcs() {
		if r.IsServer {
			servers = append(servers, ServerInfo{PID: r.PID, Port: r.SSHPort, WebPort: r.WebPort})
		}
	}
	return servers
}

// FormatPorts returns the ports a server has, such as "SSH port 40022, web
// port 40080". A port of 0 is one it doesn't.
func FormatPorts(sshPort, webPort int) string {
	var ports []string
	if sshPort > 0 {
		ports = append(ports, fmt.Sprintf("SSH port %d", sshPort))
	}
	if webPort > 0 {
		ports = append(ports, fmt.Sprintf("web port %d", webPort))
	}
	return strings.Join(ports, ", ")
}

// exeVersionPath returns the path of the installed-version file for the given
// resolved executable path. The filename is a short hex hash of the exe path
// so it is filesystem-safe regardless of the original path content.
func exeVersionPath(exePath string) string {
	sum := sha256.Sum256([]byte(exePath))
	return filepath.Join(versionsDir(), fmt.Sprintf("%x.version", sum[:8]))
}

// WriteInstalledVersion records the version that was just installed for the
// given executable. Any running instance of that binary will detect the change
// on its next poll and set RestartPending.
func (m *SessionManager) WriteInstalledVersion(exePath, newVersion string) error {
	if err := os.MkdirAll(versionsDir(), 0700); err != nil {
		return err
	}
	return os.WriteFile(exeVersionPath(exePath), []byte(newVersion+"\n"), 0644)
}

// ReadInstalledVersion returns the version recorded in the installed-version
// file for the given executable, or "" if no file exists.
func (m *SessionManager) ReadInstalledVersion(exePath string) string {
	data, err := os.ReadFile(exeVersionPath(exePath))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// SeedInstalledVersion writes currentVersion to the installed-version file
// only if no file exists yet. Never overwrites an existing value even if it
// differs from currentVersion -- a differing value may be a legitimate "a
// newer version was installed" signal from another process this one hasn't
// picked up yet, and stomping it would erase that signal for other sessions
// watching the same file.
func (m *SessionManager) SeedInstalledVersion(exePath, currentVersion string) {
	if m.ReadInstalledVersion(exePath) != "" {
		return
	}
	_ = m.WriteInstalledVersion(exePath, currentVersion)
}

// ResolvedExePath returns the real path of the current executable with symlinks resolved.
func ResolvedExePath() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	real, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return exe
	}
	return real
}

func stopRequestPath(pid int) string {
	return filepath.Join(paths.GetStateDir(), "stop."+strconv.Itoa(pid)+".request")
}

// RequestStop asks the server with the given PID to stop.
func (m *SessionManager) RequestStop(pid int) error {
	return os.WriteFile(stopRequestPath(pid), nil, 0644)
}

// ClearStopRequest takes back RequestStop.
func (m *SessionManager) ClearStopRequest(pid int) {
	_ = os.Remove(stopRequestPath(pid))
}

// StopRequested reports whether this process has been asked to stop, once per
// request.
func (m *SessionManager) StopRequested() bool {
	return os.Remove(stopRequestPath(os.Getpid())) == nil
}

// SessionLabel names the kind of session that's connected by transport, one of
// config.ConnTypes.
func SessionLabel(transport string) string {
	switch transport {
	case "local":
		return "Terminal session"
	case "ssh":
		return "SSH Server session"
	case "web":
		return "Web Server session"
	default:
		return "Session"
	}
}

// EditLockDetail returns lines saying who holds the edit lock and what they're doing, and
// for a server's session how to disconnect it, else "". EditLockLines has all of it
// together.
func EditLockDetail(info SessionInfo) (lines []string, hint string) {
	if info.Session == "" {
		return nil, ""
	}
	lines = []string{
		"{{|Warn|}}Edit lock:{{[-]}}",
		fmt.Sprintf("    %s %s", SessionLabel(info.Transport), info.FormatSession()),
		"    " + info.Activity(),
	}
	if info.Transport == "ssh" || info.Transport == "web" {
		hint = fmt.Sprintf("Use '{{|UserCommand|}}%s --disconnect{{[-]}}' to disconnect that session.", version.CommandName)
	}
	return lines, hint
}

// Activity says what the session holding the edit lock is doing. A command is
// what the user typed; a menu's title is styled text.
func (info SessionInfo) Activity() string {
	doing := info.ConnType
	if doing == "" {
		doing = "unknown"
	}
	switch info.LockSource {
	case SourceCLI:
		return fmt.Sprintf("Running CLI command '{{|RunningCommand|}}%s{{[-]}}'.", console.Literal(doing))
	case SourceConsole:
		return fmt.Sprintf("Running console command '{{|RunningCommand|}}%s{{[-]}}'.", console.Literal(doing))
	default:
		return fmt.Sprintf("In the '{{|MenuPage|}}%s{{[-]}}' menu.", doing)
	}
}

// EditLockLines returns all lock detail lines as a flat slice suitable for
// passing to logger.Warn or logger.Error. closing is appended before the
// disconnect hint when non-empty (e.g. "Cannot run '-e' while the
// configuration is being edited.").
func EditLockLines(info SessionInfo, closing string) []string {
	lines, hint := EditLockDetail(info)
	if closing != "" || hint != "" {
		lines = append(lines, "")
	}
	if closing != "" {
		lines = append(lines, closing)
	}
	if hint != "" {
		lines = append(lines, hint)
	}
	return lines
}
