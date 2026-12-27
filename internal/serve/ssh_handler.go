package serve

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"charm.land/ssh"
	"charm.land/wish/v2"
	"github.com/GhostWriters/semstyle"

	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/sessionlocks"
	"DockSTARTer2/internal/tui"
)

// sessionEnviron returns the environment that the menus get for the session with the
// given ID, whose client asked for environ and a terminal of type term. The DS2_*
// variables that describe the session are the server's to set, whatever a client sends.
func sessionEnviron(environ []string, term, clientIP, sessionID string) []string {
	own := []string{
		"DS2_CLIENT_IP=" + clientIP,
		"DS2_SESSION_ID=" + sessionID,
		"DS2_CONN_TYPE=ssh",
		"TERM=" + term,
	}
	fromClient := slices.DeleteFunc(slices.Clone(environ), func(env string) bool {
		name, _, _ := strings.Cut(env, "=")
		return slices.ContainsFunc(own, func(o string) bool { return strings.HasPrefix(o, name+"=") })
	})
	return append(fromClient, own...)
}

// terminalName names a session's terminal for people: "WezTerm/xterm-256color", or only
// the type when the client doesn't tell its program.
func terminalName(environ []string, term string) string {
	for _, env := range environ {
		if program, ok := strings.CutPrefix(env, "TERM_PROGRAM="); ok && program != "" {
			return program + "/" + term
		}
	}
	return term
}

// tuiMiddleware returns a wish middleware that runs the DS2 TUI for each
// incoming SSH session, until it ends or ctx does.
func tuiMiddleware(ctx context.Context, startMenu string) wish.Middleware {
	return func(ssh.Handler) ssh.Handler {
		return func(s ssh.Session) {
			ptyReq, windowCh, isPTY := s.Pty()
			if !isPTY {
				fmt.Fprint(s, "\r\nDS2 requires an interactive terminal (PTY). "+
					"Connect with: ssh -t ...\r\n\r\n")
				_ = s.Exit(1)
				return
			}

			sessCtx, cancel := context.WithCancel(s.Context())
			defer cancel()

			clientIP := formatIP(s.RemoteAddr().String())
			sessionID := sessionlocks.Sessions.RegisterSession(clientIP, "SSH", terminalName(s.Environ(), ptyReq.Term))
			defer sessionlocks.Sessions.UnregisterSession(sessionID)
			opts := tui.ProgramOptions{
				Input:  s,
				Output: s,
				WindowSize: windowSizes(sessCtx, ptyReq.Window.Width, ptyReq.Window.Height, windowCh,
					func(w ssh.Window) (int, int) { return w.Width, w.Height }),
				Environ:       sessionEnviron(s.Environ(), ptyReq.Term, clientIP, sessionID),
				InitialWidth:  ptyReq.Window.Width,
				InitialHeight: ptyReq.Window.Height,
			}

			logger.Info(ctx, "SSH session started from %s", s.RemoteAddr())

			go closeWhenAsked(ctx, sessCtx, sessionID, fmt.Sprintf("the SSH session from %s", s.RemoteAddr()), cancel)

			err := tui.Start(sessCtx, startMenu, opts)
			logger.Info(ctx, "SSH session ended from %s", s.RemoteAddr())
			if err != nil && !errors.Is(err, console.ErrUserAborted) {
				_ = logger.Report(ctx, fmt.Errorf("SSH session from %s: %w", s.RemoteAddr(), err))
				fmt.Fprintf(s, "\r\n%s\r\n", strings.ReplaceAll(semstyle.ToPlain(logger.ErrorText(err)), "\n", "\r\n"))
				_ = s.Exit(1)
				return
			}
			_ = s.Exit(0)
		}
	}
}
