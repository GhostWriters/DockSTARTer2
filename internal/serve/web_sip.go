package serve

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	sip "github.com/Gaurav-Gosain/sip"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/sessionlocks"
	"DockSTARTer2/internal/tui"
	"DockSTARTer2/internal/version"
)

// webUserAgentKey is the context key captureUserAgentMiddleware stores under:
// sip exposes only the client's address (sip.RemoteAddrFromContext).
type webUserAgentKey struct{}

// newWebServer builds (but does not start) sip's browser-terminal server using
// settings from cfg, which has been checked.
func newWebServer(ctx context.Context, cfg config.ServerConfig) (*sip.Server, error) {
	// sip only says that its port is taken once it serves.
	probe, err := net.Listen("tcp", fmt.Sprintf(":%d", cfg.Web.Port))
	if err != nil {
		return nil, fmt.Errorf("starting the web server: %w", err)
	}
	probe.Close()

	sipCfg := sip.DefaultConfig()
	sipCfg.Host = "0.0.0.0"
	sipCfg.Port = strconv.Itoa(cfg.Web.Port)
	sipCfg.Appearance.Title = webPageTitle()
	sipCfg.FrameAncestors = cfg.Web.FrameAncestors
	// DS2 checks the Host header itself (webHostCheckMiddleware), so a
	// refusal reaches DS2's log; sip's own check logs only to stderr.
	sipCfg.AllowedHosts = []string{"*"}

	switch cfg.Web.TLS {
	case "cert":
		sipCfg.TLSCert, sipCfg.TLSKey = cfg.Web.CertPaths()
	case "none":
		// Binding a non-loopback address without TLS is refused by sip
		// unless explicitly permitted -- this is that explicit opt-in.
		sipCfg.AllowInsecureNoTLS = true
		logger.Warn(ctx, "Web server is running over plain HTTP (server.web.tls = \"none\"). "+
			"Traffic, including any auth.mode = \"password\" credentials, is unencrypted.")
	default:
		// sip generates and manages its own self-signed keypair rather than
		// requiring an operator-supplied certificate for a LAN home-server
		// tool. Browsers show a one-time warning on first visit.
		sipCfg.AutoTLS = true
	}

	if hosts, ok := webAllowedHosts(cfg); ok {
		sipCfg.ConnectMiddleware = append(sipCfg.ConnectMiddleware, webHostCheckMiddleware(ctx, hosts, cfg.Web.AllowedHosts))
	}
	sipCfg.ConnectMiddleware = append(sipCfg.ConnectMiddleware, captureUserAgentMiddleware)
	if !noAuth(ctx, cfg, "Web") {
		sipCfg.ConnectMiddleware = append(sipCfg.ConnectMiddleware, sipPasswordAuthMiddleware(cfg.Auth.Password))
	}

	return sip.NewServer(sipCfg), nil
}

// webAllowedHosts returns the host names a session's Host header may carry,
// and false when no Host check applies. The check guards against DNS
// rebinding, so it applies only with no TLS and no password: with TLS the
// browser rejects the certificate, which doesn't cover a rebinding page's
// name, and such a page can't supply the password. "*" in
// server.web.allowed_hosts turns it off. Otherwise it is
// server.web.allowed_hosts plus the machine's hostname.
func webAllowedHosts(cfg config.ServerConfig) ([]string, bool) {
	if cfg.Web.TLS != "none" || cfg.Auth.Mode == "password" || slices.Contains(cfg.Web.AllowedHosts, "*") {
		return nil, false
	}
	hosts := append([]string{}, cfg.Web.AllowedHosts...)
	if hostname, err := os.Hostname(); err == nil && hostname != "" {
		hosts = append(hosts, hostname)
	}
	return hosts, true
}

// webHostRefusalLogInterval is the least time between logged Host refusals,
// so a client sending refused names can't grow the log without bound.
const webHostRefusalLogInterval = time.Minute

// webHostCheckMiddleware refuses a session whose Host header isn't an IP
// address, localhost, a name under .localhost, or one of hosts. A
// rebinding page always sends its own DNS name, so IP addresses are safe.
// Refusals are logged with the command that allows the name alongside the
// configured ones, since the browser can't show why the terminal didn't
// connect: the first at once, then at most one per
// webHostRefusalLogInterval, counting those in between.
func webHostCheckMiddleware(ctx context.Context, hosts, configured []string) sip.ConnectMiddleware {
	var limit logLimiter
	return func(next sip.ConnectHandler) sip.ConnectHandler {
		return func(r *http.Request) error {
			host := normalizeHost(r.Host)
			if !webHostAllowed(host, hosts) {
				if logIt, skipped := limit.allow(time.Now(), webHostRefusalLogInterval); logIt {
					more := ""
					if skipped > 0 {
						more = fmt.Sprintf(" (%d more refused since the last report)", skipped)
					}
					allow := strings.Join(append(slices.Clone(configured), host), " ")
					logger.Warn(ctx, "Refused a web session for host name '{{|Var|}}%s{{[-]}}' from %s%s. Allow it with '{{|UserCommand|}}%s --config-web-hosts %s{{[-]}}'.",
						console.Literal(host), r.RemoteAddr, more, version.CommandName, console.Literal(allow))
				}
				return &sip.ConnectError{
					Status: http.StatusForbidden,
					Body:   "This server does not answer to this host name.",
				}
			}
			return next(r)
		}
	}
}

// logLimiter spaces out repeated log lines. The zero value is ready to use.
type logLimiter struct {
	mu       sync.Mutex
	last     time.Time
	unlogged int
}

// allow reports whether an event at now should be logged, at most once per
// interval, and how many events went unlogged since the last one that was.
func (l *logLimiter) allow(now time.Time, interval time.Duration) (bool, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.last.IsZero() && now.Sub(l.last) < interval {
		l.unlogged++
		return false, 0
	}
	skipped := l.unlogged
	l.last, l.unlogged = now, 0
	return true, skipped
}

// webHostAllowed reports whether a normalized host name may reach the web
// server: an IP address, localhost or a name under .localhost (browsers
// resolve those to loopback themselves), or one of hosts.
func webHostAllowed(host string, hosts []string) bool {
	if host == "" {
		return false
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return true
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	return slices.ContainsFunc(hosts, func(h string) bool { return normalizeHost(h) == host })
}

// normalizeHost drops the port, IPv6 brackets and a trailing dot from a host
// name, and lowers its case.
func normalizeHost(h string) string {
	if host, _, err := net.SplitHostPort(h); err == nil {
		h = host
	}
	return strings.ToLower(strings.TrimSuffix(strings.Trim(h, "[]"), "."))
}

// webPageTitle is the browser tab title: the OS hostname distinguishes
// instances sharing one reverse-proxy domain, where location.hostname alone
// can't.
func webPageTitle() string {
	hostname, err := os.Hostname()
	if err != nil {
		return version.ApplicationName
	}
	return fmt.Sprintf("%s (%s)", version.ApplicationName, hostname)
}

// captureUserAgentMiddleware stashes the connecting browser's User-Agent
// into the request context, the same pattern sip's own WithRemoteAddr uses,
// so it's readable later via sess.Context().
func captureUserAgentMiddleware(next sip.ConnectHandler) sip.ConnectHandler {
	return func(r *http.Request) error {
		r = r.WithContext(context.WithValue(r.Context(), webUserAgentKey{}, r.UserAgent()))
		return next(r)
	}
}

// sipPasswordAuthMiddleware returns a sip ConnectMiddleware performing HTTP
// Basic Auth against passwordHash (a bcrypt hash, matching the SSH server's
// own password auth) -- sip's built-in BasicUsername/BasicPassword config
// fields do a plain string compare, which can't be used against a bcrypt
// hash directly.
func sipPasswordAuthMiddleware(passwordHash string) sip.ConnectMiddleware {
	return func(next sip.ConnectHandler) sip.ConnectHandler {
		return func(r *http.Request) error {
			_, pw, ok := r.BasicAuth()
			if !ok || !checkPassword(pw, passwordHash) {
				headers := make(http.Header)
				headers.Add("WWW-Authenticate", `Basic realm="DockSTARTer2"`)
				return &sip.ConnectError{
					Status:  http.StatusUnauthorized,
					Headers: headers,
					Body:    "Unauthorized",
				}
			}
			return next(r)
		}
	}
}

// newSipProgramHandler returns the handler sip calls for every new browser
// connection, which runs the DS2 TUI until the session ends or ctx does. sip
// gives each session its own real remote address, so nothing here needs the
// SSH handler's protection against values a client made up.
func newSipProgramHandler(ctx context.Context, startMenu string) sip.ProgramHandler {
	return func(sess sip.Session) *tea.Program {
		clientIP := formatIP(sip.RemoteAddrFromContext(sess.Context()))
		userAgent, _ := sess.Context().Value(webUserAgentKey{}).(string)
		terminal := simplifyUserAgent(userAgent)

		sessionID := sessionlocks.Sessions.RegisterSession(clientIP, "Web", terminal)

		pty := sess.Pty()
		opts := tui.ProgramOptions{
			Input:  sess,
			Output: sess,
			WindowSize: windowSizes(sess.Context(), pty.Width, pty.Height, sess.WindowChanges(),
				func(w sip.WindowSize) (int, int) { return w.Width, w.Height }),
			Environ: []string{
				"TERM=xterm-256color",
				"DS2_CLIENT_IP=" + clientIP,
				"DS2_SESSION_ID=" + sessionID,
				"DS2_CONN_TYPE=web",
			},
			InitialWidth:  pty.Width,
			InitialHeight: pty.Height,
		}

		p, finish, err := tui.StartForSession(sess.Context(), startMenu, opts)
		if err != nil {
			_ = logger.Report(ctx, fmt.Errorf("Web session from %s failed to start: %w", clientIP, err))
			sessionlocks.Sessions.UnregisterSession(sessionID)
			return nil
		}

		logger.Info(ctx, "Web session started from %s", clientIP)
		go closeWhenAsked(ctx, sess.Context(), sessionID, "the web session from "+clientIP, p.Quit)

		// sess.Context() ends once the program's Run() call (which sip itself
		// makes) returns, so the cleanup Start would do itself after its own
		// p.Run() call waits for it here.
		go func() {
			<-sess.Context().Done()
			finish()
			sessionlocks.Sessions.UnregisterSession(sessionID)
			logger.Info(ctx, "Web session ended from %s", clientIP)
		}()

		return p
	}
}

// simplifyUserAgent returns a short browser name from a User-Agent string.
// Falls back to the raw string if no known browser is detected.
func simplifyUserAgent(ua string) string {
	if ua == "" {
		return ""
	}
	switch {
	case strings.Contains(ua, "Edg/") || strings.Contains(ua, "Edge/"):
		return "Edge"
	case strings.Contains(ua, "OPR/") || strings.Contains(ua, "Opera"):
		return "Opera"
	case strings.Contains(ua, "Chrome/"):
		return "Chrome"
	case strings.Contains(ua, "Safari/") && strings.Contains(ua, "Version/"):
		return "Safari"
	case strings.Contains(ua, "Firefox/"):
		return "Firefox"
	default:
		// Return first token as a best-effort name
		if idx := strings.IndexAny(ua, " /"); idx > 0 {
			return ua[:idx]
		}
		return ua
	}
}
