package serve

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/GhostWriters/semstyle"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/sessionlocks"
	"DockSTARTer2/internal/update"
	"DockSTARTer2/internal/version"
)

// CheckStartupStatus logs information about other running instances of the
// application. Called during startup so the user is aware of concurrent
// sessions. Suppressed when no other instances are running.
func CheckStartupStatus(ctx context.Context) {
	procs := sessionlocks.Sessions.ListProcInfos()
	if len(procs) == 0 {
		return
	}
	logger.Warn(ctx, instanceLines(procs, sessionlocks.Sessions.ListConnectedSessions(), sessionlocks.Sessions.ReadEditInfo()))
}

// instanceLines lists procs, servers first, each server with its sessions.
// What holds the edit lock is under the instance or session that has it.
func instanceLines(procs []sessionlocks.ProcInfo, sessions []sessionlocks.ConnectedSession, edit sessionlocks.SessionInfo) []string {
	procs = slices.SortedFunc(slices.Values(procs), func(a, b sessionlocks.ProcInfo) int {
		if a.IsServer != b.IsServer {
			if a.IsServer {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.PID, b.PID)
	})
	editLine := "{{|Warn|}}Edit lock:{{[-]}} " + edit.Activity()

	lines := []string{fmt.Sprintf("Other %s instances running:", version.ApplicationName)}
	for _, p := range procs {
		var tag string
		switch {
		case p.IsServer:
			// Its connections show under Connected: instead.
			var ports []string
			if p.SSHPort > 0 {
				ports = append(ports, fmt.Sprintf("SSH Server Port: {{|Version|}}%d{{[-]}}", p.SSHPort))
			}
			if p.WebPort > 0 {
				ports = append(ports, fmt.Sprintf("Web Server Port: {{|Version|}}%d{{[-]}}", p.WebPort))
			}
			tag = strings.Join(ports, ", ")
		case p.SSHClient != "":
			tag = fmt.Sprintf("SSH: {{|IPAddress|}}%s{{[-]}}%s", p.SSHClient, terminalSuffix(p.Terminal))
		default:
			tag = "Local" + terminalSuffix(p.Terminal)
		}
		if tag != "" {
			tag = " [" + tag + "]"
		}

		cmdLine := p.ExePath
		if p.Args != "" {
			cmdLine += " " + p.Args
		}
		lines = append(lines,
			fmt.Sprintf("\tPID {{|Version|}}%-7d{{[-]}} [%s]%s", p.PID, update.AppVersionLink(p.Version), tag),
			fmt.Sprintf("\t\t{{|RunningCommand|}}%s{{[-]}}", console.Literal(cmdLine)),
		)

		// The process holding the lock may do so for one of its sessions.
		editing := p.PID == edit.PID
		var connected []string
		for _, cs := range sessions {
			if cs.ServerPID != p.PID {
				continue
			}
			connected = append(connected, fmt.Sprintf("\t\t\t%s: %s", cs.ConnType, cs.FormatSession()))
			if editing && cs.ID == edit.SessionID {
				connected = append(connected, "\t\t\t\t"+editLine)
				editing = false
			}
		}
		if editing {
			lines = append(lines, "\t\t"+editLine)
		}
		if len(connected) > 0 {
			lines = append(lines, "\t\t{{|Warn|}}Connected:{{[-]}}")
			lines = append(lines, connected...)
		}
	}
	return lines
}

// terminalSuffix returns a terminal's name to put after where it is, or "" if
// it isn't known.
func terminalSuffix(terminal string) string {
	if terminal == "" {
		return ""
	}
	return " ({{|RunningCommand|}}" + console.Literal(terminal) + "{{[-]}})"
}

// PrintServerStatus prints the current server and session state to stdout.
func PrintServerStatus(_ context.Context, cfg config.ServerConfig) {
	service := "not installed"
	if installed, _ := ServiceInstalled(); installed {
		service = "installed, disabled (won't start at boot)"
		if ServiceEnabled() {
			service = "installed, enabled (starts at boot)"
		}
	}
	fmt.Println("Service:     " + service)

	servers := sessionlocks.Sessions.ListServerInfos()
	for _, s := range servers {
		if s.Port > 0 {
			fmt.Printf("SSH Server:  port %d (running, PID %d)\n", s.Port, s.PID)
		}
		if s.WebPort > 0 {
			fmt.Printf("Web Server:  port %d (running, PID %d)\n", s.WebPort, s.PID)
		}
	}
	if len(servers) == 0 {
		fmt.Println("SSH Server:  " + stoppedServer(cfg.SSH.Port))
		fmt.Println("Web Server:  " + stoppedServer(cfg.Web.Port))
	}

	editing := "no active editor"
	if edit := sessionlocks.Sessions.ReadEditInfo(); edit.PID != 0 {
		editing = fmt.Sprintf("%s %s. %s", sessionlocks.SessionLabel(edit.Transport), edit.FormatSession(), edit.Activity())
	}
	fmt.Println(console.Unliteral(semstyle.Sprintf("Editing:     %s", editing)))
}

func stoppedServer(port int) string {
	if port == 0 {
		return "not configured"
	}
	return fmt.Sprintf("port %d (stopped)", port)
}
