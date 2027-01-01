// Package serve implements the optional SSH and web servers that allow remote
// access to the DS2 TUI. All server functionality is disabled by default and
// must be explicitly enabled in dockstarter2.toml.
package serve

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"charm.land/ssh"
	"charm.land/wish/v2"
	"charm.land/wish/v2/logging"
	sip "github.com/Gaurav-Gosain/sip"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/sessionlocks"
	"DockSTARTer2/internal/tui"
	"DockSTARTer2/internal/version"
)

func init() {
	config.ServerTLSDefaultHook = applyServerTLSDefault
}

// applyServerTLSDefault sets server.web.tls for a config file without it (see
// config.ServerTLSDefaultHook). The default needs HTTPS, which would break the
// links and bookmarks to a web server in use, so one keeps plain HTTP.
//
// server.web.port doesn't tell whether one is in use: the embedded default
// config has a port too. A server that runs or is installed as a service does.
// One only ever started by hand, and stopped now, leaves no trace and gets the
// default.
func applyServerTLSDefault(conf *config.AppConfig, present map[string]bool) {
	if !present["server.web.tls"] && serverAlreadyInUse() {
		conf.Server.Web.TLS = "none"
	}
}

// serverAlreadyInUse reports whether this installation has a web server that runs, or a
// server installed as a service.
func serverAlreadyInUse() bool {
	for _, p := range sessionlocks.Sessions.ListProcInfos() {
		if p.IsServer && p.WebPort > 0 {
			return true
		}
	}
	installed, err := ServiceInstalled()
	return err == nil && installed
}

// StartServer runs whichever of the SSH (wish) and web (sip) servers have a port
// configured, until ctx is done. It returns an error if one can't start.
func StartServer(ctx context.Context, cfg config.ServerConfig, startMenu string) error {
	// Ending this context stops the servers and closes their sessions. A
	// session that applies an update does so through the hook, which lets
	// main() pick up PendingReExec and exec the new binary.
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	console.DaemonShutdown = stop
	defer func() { console.DaemonShutdown = nil }()

	// A plain kill stops them the same way; a second one ends the process at once.
	ctx, stopSignals := signal.NotifyContext(ctx, syscall.SIGTERM)
	defer stopSignals()
	context.AfterFunc(ctx, stopSignals)

	if err := cfg.Check(); err != nil {
		return err
	}

	var sshServer *ssh.Server
	var sshListener net.Listener
	if cfg.SSH.Port > 0 {
		var err error
		if sshServer, err = newSSHServer(ctx, cfg, startMenu); err != nil {
			return err
		}
		if sshListener, err = net.Listen("tcp", sshServer.Addr); err != nil {
			return fmt.Errorf("starting the SSH server: %w", err)
		}
		defer sshListener.Close()
	}
	var webServer *sip.Server
	if cfg.Web.Port > 0 {
		var err error
		if webServer, err = newWebServer(ctx, cfg); err != nil {
			return err
		}
	}

	if err := sessionlocks.Sessions.AcquireServer(cfg.SSH.Port, cfg.Web.Port); err != nil {
		logger.Warn(ctx, "Could not record that the server is running: %v", err)
	}
	defer sessionlocks.Sessions.ReleaseServer()

	// Show other processes' runs (e.g. a CLI run from a shell) in the sessions'
	// log panels as they log.
	logger.ListenForLogs(ctx)

	// Update proc registration with server port info so other instances
	// can display it in startup warnings. Only meaningful in the daemon process.
	if console.IsDaemon {
		var ports []string
		if cfg.SSH.Port > 0 {
			ports = append(ports, fmt.Sprintf("SSH:%d", cfg.SSH.Port))
		}
		if cfg.Web.Port > 0 {
			ports = append(ports, fmt.Sprintf("Web:%d", cfg.Web.Port))
		}
		sessionlocks.Sessions.UpdateProcConnInfo(strings.Join(ports, " "))
	}

	// errCh carries the first failure from either server; a nil send means
	// that server stopped cleanly (context cancellation).
	errCh := make(chan error, 2)
	running := 0

	if webServer != nil {
		running++
		logger.Notice(ctx, "Web server started on port %d", cfg.Web.Port)
		go func() {
			err := webServer.ServeWithProgram(ctx, newSipProgramHandler(ctx, startMenu))
			if err != nil {
				err = fmt.Errorf("web server: %w", err)
			}
			errCh <- err
		}()
	}

	if sshServer != nil {
		running++
		logger.Notice(ctx, "SSH server started on port %d", cfg.SSH.Port)
		go func() {
			<-ctx.Done()
			shutCtx, shutCancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer shutCancel()
			_ = sshServer.Shutdown(shutCtx)
		}()
		go func() {
			err := sshServer.Serve(sshListener)
			if errors.Is(err, ssh.ErrServerClosed) {
				err = nil
			}
			if err != nil {
				err = fmt.Errorf("SSH server: %w", err)
			}
			errCh <- err
		}()
	}

	// Watch for a file-based stop request (written by `ds2 --server stop`).
	go func() {
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if sessionlocks.Sessions.StopRequested() {
					stop()
					return
				}
			}
		}
	}()

	// Poll for a binary update independent of any connected session -- a
	// per-session watcher only runs while someone is connected, so an idle
	// daemon would otherwise never notice an update until the next connection.
	tui.StartDaemonRestartWatcher(ctx)

	// Wait for every started server to stop; report the first real error.
	var firstErr error
	for range running {
		if err := <-errCh; err != nil && firstErr == nil {
			firstErr = err
			stop()
		}
	}

	// The servers don't wait for their sessions to clean up, such as to let go of the
	// edit lock, which replacing the process next would cut short (see update.ReExec).
	// Only for as long as the SSH server's own shutdown gets, as one may be stuck; the
	// process ends either way, and what's left of it here too.
	waited := make(chan struct{})
	go func() {
		tui.WaitForActiveSessions()
		close(waited)
	}()
	select {
	case <-waited:
	case <-time.After(5 * time.Second):
		logger.Warn(ctx, "Timed out waiting for active sessions to finish cleanup.")
	}

	return firstErr
}

// noAuth reports whether a server lets everyone in, and warns if it does.
func noAuth(ctx context.Context, cfg config.ServerConfig, server string) bool {
	if cfg.Auth.Mode != "none" && cfg.Auth.Mode != "" {
		return false
	}
	logger.Warn(ctx, "%s server is running with no authentication (server.auth.mode = \"none\"). "+
		"This is insecure — anyone on the network can connect.", server)
	return true
}

// newSSHServer builds (but does not start) the wish SSH server using
// settings from cfg, which has been checked.
func newSSHServer(ctx context.Context, cfg config.ServerConfig, startMenu string) (*ssh.Server, error) {
	hostKeyPath := cfg.HostKeyPath()
	if err := os.MkdirAll(filepath.Dir(hostKeyPath), 0700); err != nil {
		return nil, fmt.Errorf("creating host key directory: %w", err)
	}

	opts := []ssh.Option{
		wish.WithAddress(fmt.Sprintf(":%d", cfg.SSH.Port)),
		wish.WithHostKeyPath(hostKeyPath),
		wish.WithMiddleware(
			tuiMiddleware(ctx, startMenu),
			logging.Middleware(),
		),
	}

	// Configure authentication. Every branch must register exactly one
	// PublicKeyHandler (wish.WithPublicKeyAuth / wish.WithAuthorizedKeys each
	// set the same underlying field, so two calls would overwrite each other).
	switch {
	case noAuth(ctx, cfg, "SSH"):
		// With no handler at all, a client gets in without a key as well.

	case cfg.Auth.Mode == "pubkey":
		keysFile := cfg.Auth.KeysPath()
		// It's read at each login, so what's wrong with it can still be put right.
		if f, err := os.Open(keysFile); err != nil {
			logger.Warn(ctx, "Nobody can log in to the SSH server until its authorized keys file can be read: %v", err)
		} else {
			f.Close()
		}
		opts = append(opts, wish.WithPublicKeyAuth(func(_ ssh.Context, key ssh.PublicKey) bool {
			return authorizedKeysContains(ctx, keysFile, key)
		}))

	default:
		opts = append(opts, wish.WithPasswordAuth(func(_ ssh.Context, password string) bool {
			return checkPassword(password, cfg.Auth.Password)
		}))
	}

	srv, err := wish.NewServer(opts...)
	if err != nil {
		return nil, fmt.Errorf("creating SSH server: %w", err)
	}

	// wish.WithHostKeyPath generates the key file itself (on first run) but
	// doesn't guarantee restrictive permissions on it -- pin them explicitly
	// rather than relying on the library's default or the OS umask.
	if err := os.Chmod(hostKeyPath, 0600); err != nil {
		logger.Warn(ctx, "Could not restrict host key file permissions: %v", err)
	}
	return srv, nil
}

// FindServersByPort returns all server instances that use targetPort as either
// their SSH or web port. Returns all servers if targetPort is 0.
func FindServersByPort(targetPort int) []sessionlocks.ServerInfo {
	servers := sessionlocks.Sessions.ListServerInfos()
	if targetPort == 0 {
		return servers
	}
	var matched []sessionlocks.ServerInfo
	for _, s := range servers {
		if s.Port == targetPort || s.WebPort == targetPort {
			matched = append(matched, s)
		}
	}
	return matched
}

// StopServer signals server daemon(s) to shut down gracefully.
// If targetPort is non-zero, only instances using that port are stopped.
// If targetPort is zero, all instances are stopped.
// If force is true, processes are killed after the timeout.
func StopServer(ctx context.Context, force bool, targetPort int) error {
	servers := FindServersByPort(targetPort)
	if len(servers) == 0 {
		if targetPort != 0 {
			logger.Warn(ctx, "No running server found on port %d.", targetPort)
		} else {
			logger.Notice(ctx, "Server is not running.")
		}
		return nil
	}

	for _, s := range servers {
		logger.Info(ctx, "Requesting graceful server stop (PID %d, %s).", s.PID, sessionlocks.FormatPorts(s.Port, s.WebPort))
		if err := sessionlocks.Sessions.RequestStop(s.PID); err != nil {
			return fmt.Errorf("requesting the server to stop: %w", err)
		}
		// The server takes it back itself unless it is stuck.
		defer sessionlocks.Sessions.ClearStopRequest(s.PID)
	}

	timeout := 10 * time.Second
	if force {
		timeout = 5 * time.Second
	}
	running := func() []sessionlocks.ServerInfo {
		return slices.DeleteFunc(slices.Clone(servers), func(s sessionlocks.ServerInfo) bool {
			return !sessionlocks.ProcessExists(s.PID)
		})
	}
	if !sessionlocks.WaitUntil(ctx, timeout, func() bool { return len(running()) == 0 }) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !force {
			return fmt.Errorf("the server did not stop within %s; '%s --force --server stop' stops it by force", timeout, version.CommandName)
		}
		for _, s := range running() {
			logger.Warn(ctx, "Server did not stop gracefully — forcing stop (PID %d).", s.PID)
			if p, err := os.FindProcess(s.PID); err == nil {
				_ = p.Kill()
			}
		}
	}

	logger.Notice(ctx, "Server stopped.")
	return nil
}

// sessionLabel names a connected session, as styled text.
func sessionLabel(cs sessionlocks.ConnectedSession) string {
	return cs.ConnType + " Server session " + cs.FormatSession()
}

// Disconnect closes the session editing the configuration (see
// sessionlocks.SessionManager.Disconnect).
func Disconnect(ctx context.Context, force bool) error {
	if !sessionlocks.Sessions.IsEditLocked() {
		logger.Warn(ctx, "No active editor session to disconnect.")
		return nil
	}
	if err := sessionlocks.Sessions.Disconnect(ctx, force); err != nil {
		if errors.Is(err, sessionlocks.ErrStillEditing) && !force {
			return fmt.Errorf("%w; '%s --force --disconnect' stops the program it runs in, which for a server ends every session", err, version.CommandName)
		}
		return err
	}
	logger.Notice(ctx, "Editor session disconnected.")
	return nil
}

// DisconnectSessions disconnects connected sessions matching target.
// target may be "all", "web", "ssh", an IP address, or a port number, which
// matches the sessions on a server instance using that SSH or web port.
func DisconnectSessions(ctx context.Context, target string) error {
	matches := func(cs sessionlocks.ConnectedSession) bool { return cs.ClientIP == formatIP(target) }
	switch target {
	case "all":
		matches = func(sessionlocks.ConnectedSession) bool { return true }
	case "web":
		matches = func(cs sessionlocks.ConnectedSession) bool { return cs.ConnType == "Web" }
	case "ssh":
		matches = func(cs sessionlocks.ConnectedSession) bool { return cs.ConnType == "SSH" }
	default:
		if port, err := strconv.Atoi(target); err == nil && port > 0 {
			servers := FindServersByPort(port)
			matches = func(cs sessionlocks.ConnectedSession) bool {
				return slices.ContainsFunc(servers, func(s sessionlocks.ServerInfo) bool { return s.PID == cs.ServerPID })
			}
		}
	}

	connected := func() []sessionlocks.ConnectedSession {
		return slices.DeleteFunc(sessionlocks.Sessions.ListConnectedSessions(), func(cs sessionlocks.ConnectedSession) bool { return !matches(cs) })
	}
	asked := connected()
	if len(asked) == 0 {
		logger.Warn(ctx, "No matching sessions found for target '{{|Var|}}%s{{[-]}}'.", console.Literal(target))
		return nil
	}
	for _, cs := range asked {
		if err := sessionlocks.Sessions.RequestSessionDisconnect(cs.ID); err != nil {
			return fmt.Errorf("requesting a session to disconnect: %w", err)
		}
		defer sessionlocks.Sessions.ClearSessionDisconnectRequest(cs.ID)
	}

	// Of those asked: one that connects meanwhile isn't meant.
	left := func() []sessionlocks.ConnectedSession {
		now := connected()
		return slices.DeleteFunc(slices.Clone(asked), func(cs sessionlocks.ConnectedSession) bool {
			return !slices.ContainsFunc(now, func(c sessionlocks.ConnectedSession) bool { return c.ID == cs.ID })
		})
	}
	sessionlocks.WaitUntil(ctx, 10*time.Second, func() bool { return len(left()) == 0 })

	still := left()
	for _, cs := range asked {
		if !slices.Contains(still, cs) {
			logger.Notice(ctx, "Disconnected session: %s.", sessionLabel(cs))
		}
	}
	for _, cs := range still {
		logger.Error(ctx, "Failed to disconnect session: %s.", sessionLabel(cs))
	}
	if len(still) > 0 {
		return logger.Reported(errors.New("not every session closed"))
	}
	return nil
}
