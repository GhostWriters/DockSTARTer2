package cmd

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"

	"DockSTARTer2/internal/commands"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/serve"
	"DockSTARTer2/internal/sessionlocks"
	"DockSTARTer2/internal/version"
)

// parsePortArgs reads up to two ports from the start of args. One that is
// missing or "" is -1, which keeps the port as it is; 0 turns its server off.
func parsePortArgs(args []string) (first, second int) {
	ports := [2]int{-1, -1}
	for i := range min(len(args), len(ports)) {
		if args[i] == "" {
			continue
		}
		port, err := strconv.Atoi(args[i])
		if err != nil {
			break
		}
		ports[i] = port
	}
	return ports[0], ports[1]
}

// handleServer routes --server [subcommand] to the appropriate handler.
// No subcommand defaults to "status".
//
// The ports each subcommand takes:
//
//	start     [sshPort [webPort]]
//	start-ssh [sshPort]                        -- no web server, whatever the config says
//	start-web [webPort]                        -- no SSH server, whatever the config says
//	stop      [port]                           -- 0 or "" stops all
//	restart   [port [newSshPort [newWebPort]]] -- 0 or "" targets the single instance
//	install   [sshPort [webPort]]
//	enable    [sshPort [webPort]]
func handleServer(ctx context.Context, group *commands.CommandGroup, state *commands.CmdState, conf *config.AppConfig) error {
	sub := "status"
	if len(group.Args) > 0 {
		sub = group.Args[0]
	}
	tail := group.Args[min(1, len(group.Args)):]
	first, second := parsePortArgs(tail)

	switch sub {
	case "status":
		serve.PrintServerStatus(ctx, conf.Server)
		return nil
	case "start":
		return handleServerStart(ctx, conf, first, second)
	case "start-ssh":
		return handleServerStart(ctx, conf, first, 0)
	case "start-web":
		return handleServerStart(ctx, conf, 0, first)
	case "stop":
		return serve.StopServer(ctx, state.Force, max(first, 0))
	case "restart":
		newSSHPort, newWebPort := parsePortArgs(tail[min(1, len(tail)):])
		return handleServerRestart(ctx, state, conf, max(first, 0), newSSHPort, newWebPort)
	case "disconnect":
		return handleDisconnect(ctx, state, tail)
	case "install":
		return handleServerInstall(ctx, first, second)
	case "uninstall":
		if err := serve.UninstallService(ctx); err != nil {
			return err
		}
		logger.Notice(ctx, "Service uninstalled.")
		return nil
	case "enable":
		return handleServerEnable(ctx, first, second)
	case "disable":
		if err := serve.DisableService(ctx); err != nil {
			return err
		}
		logger.Notice(ctx, "Service disabled — the server will no longer start automatically at boot.")
		return nil
	default:
		return fmt.Errorf("unknown server subcommand %q", sub)
	}
}

// handleServerStart starts the server in the background. sshPort and webPort
// are as parsePortArgs has them.
func handleServerStart(ctx context.Context, conf *config.AppConfig, sshPort, webPort int) error {
	if sshPort < 0 {
		sshPort = conf.Server.SSH.Port
	}
	if webPort < 0 {
		webPort = conf.Server.Web.Port
	}
	server := conf.Server
	server.SSH.Port, server.Web.Port = sshPort, webPort
	if err := server.Check(); err != nil {
		return fmt.Errorf("Cannot start the server: %w", err)
	}

	for _, s := range sessionlocks.Sessions.ListServerInfos() {
		if (sshPort > 0 && s.Port == sshPort) || (webPort > 0 && s.WebPort == webPort) {
			logger.Notice(ctx, "Server is already running (PID %d, %s).", s.PID, sessionlocks.FormatPorts(s.Port, s.WebPort))
			return nil
		}
	}

	execPath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("finding executable path: %w", err)
	}

	var portArgs []string
	if sshPort != conf.Server.SSH.Port || webPort != conf.Server.Web.Port {
		// Both ports go together, even one that is 0, so the daemon can tell
		// "turned off" apart from "as in the config".
		portArgs = append(portArgs, strconv.Itoa(sshPort), strconv.Itoa(webPort))
	}

	logger.Notice(ctx, "Starting server in the background on %s.", sessionlocks.FormatPorts(sshPort, webPort))
	pid, err := serve.StartDaemon(ctx, execPath, portArgs)
	if err != nil {
		return err
	}
	logger.Notice(ctx, "Server started (PID %d).", pid)
	return nil
}

// handleServeDaemon runs the servers until they are stopped, for
// --server-daemon: how --server start and the OS service run them.
//
// group.Args may end in nav args such as ["--menu", "start-options"] or
// ["--start-edit-app", "plex"], which a restart adds to restore the page
// sessions were on when they reconnect.
func handleServeDaemon(ctx context.Context, group *commands.CommandGroup, conf *config.AppConfig) error {
	console.IsDaemon = true
	console.DaemonArgs = os.Args[1:]
	sshPort, webPort := parsePortArgs(group.Args)
	if sshPort >= 0 {
		conf.Server.SSH.Port = sshPort
	}
	if webPort >= 0 {
		conf.Server.Web.Port = webPort
	}
	return serve.StartServer(ctx, conf.Server, extractNavArg(group.Args))
}

// extractNavArg parses nav args appended after --server-daemon and returns
// the startMenu string to pass to the TUI (e.g. "start-options", "plex").
// Returns "" if no nav arg is found.
func extractNavArg(args []string) string {
	for i, arg := range args {
		switch arg {
		case "--menu", "-M":
			if i+1 < len(args) {
				return args[i+1]
			}
		case "--start-edit-global", "--edit-global":
			return "edit-global"
		case "--start-edit-app", "--edit-app":
			if i+1 < len(args) {
				return "edit-app:" + args[i+1]
			}
		}
	}
	return ""
}

// handleServerRestart stops the server on targetPort, or all of them for 0, and starts
// them again, or a new one if none was running. New ports only apply to a single server;
// one that isn't given is -1, and stays as it was.
func handleServerRestart(ctx context.Context, state *commands.CmdState, conf *config.AppConfig, targetPort, newSSHPort, newWebPort int) error {
	targets := serve.FindServersByPort(targetPort)

	newPorts := newSSHPort != -1 || newWebPort != -1
	if newPorts && len(targets) > 1 {
		logger.Warn(ctx, "Multiple server instances matched — cannot determine which to restart with new ports. Restarting all matched instances without changing ports.")
		newPorts = false
	}

	if err := serve.StopServer(ctx, state.Force, targetPort); err != nil {
		return err
	}

	if !newPorts {
		for _, s := range targets {
			if err := handleServerStart(ctx, conf, s.Port, s.WebPort); err != nil {
				return err
			}
		}
		if len(targets) == 0 && targetPort == 0 {
			return handleServerStart(ctx, conf, -1, -1)
		}
		return nil
	}

	// What isn't given comes from the stopped instance, or else the config.
	origSSHPort, origWebPort := -1, -1
	if len(targets) == 1 {
		origSSHPort, origWebPort = targets[0].Port, targets[0].WebPort
	}
	if newSSHPort <= 0 {
		newSSHPort = origSSHPort
	}
	if newWebPort == -1 {
		newWebPort = origWebPort
	}
	return handleServerStart(ctx, conf, newSSHPort, newWebPort)
}

// handleDisconnect is --disconnect and --server disconnect: it closes the
// editing session, or the sessions matching args' target (see
// serve.DisconnectSessions).
func handleDisconnect(ctx context.Context, state *commands.CmdState, args []string) error {
	if len(args) == 0 || args[0] == "" {
		return serve.Disconnect(ctx, state.Force)
	}
	return serve.DisconnectSessions(ctx, args[0])
}

// installService writes the OS service unit for the server daemon.
func installService(ctx context.Context, sshPort, webPort int) error {
	execPath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("finding executable path: %w", err)
	}
	return serve.InstallService(ctx, execPath, sshPort, webPort)
}

// servicePorts says which ports an installed service uses.
func servicePorts(sshPort, webPort int) string {
	if ports := sessionlocks.FormatPorts(sshPort, webPort); ports != "" {
		return "on " + ports
	}
	return "(ports from config)"
}

// handleServerInstall installs the OS service, without enabling it.
func handleServerInstall(ctx context.Context, sshPort, webPort int) error {
	if err := installService(ctx, sshPort, webPort); err != nil {
		return err
	}
	// Enabling installs the service again, so it needs the ports too.
	enable := []string{version.CommandName, "--server", "enable"}
	if sshPort >= 0 || webPort >= 0 {
		for _, port := range []int{sshPort, webPort} {
			word := `""`
			if port >= 0 {
				word = strconv.Itoa(port)
			}
			enable = append(enable, word)
		}
	}
	logger.Notice(ctx, "Service installed %s. Run '{{|UserCommand|}}%s{{[-]}}' to start it at boot.", servicePorts(sshPort, webPort), strings.Join(enable, " "))
	return nil
}

// handleServerEnable enables and starts the OS service.
// Always reinstalls the unit file so ExecStart reflects the current binary path.
func handleServerEnable(ctx context.Context, sshPort, webPort int) error {
	if err := installService(ctx, sshPort, webPort); err != nil {
		return err
	}
	if err := serve.EnableService(ctx); err != nil {
		return err
	}
	logger.Notice(ctx, "Service enabled %s — the server will start automatically at boot.", servicePorts(sshPort, webPort))
	return nil
}

func init() {
	commands.Handle(func(c *commands.Call) error {
		return handleServer(c.Ctx, c.Group, c.State, c.Conf)
	}, "--server")
	commands.Handle(func(c *commands.Call) error {
		return handleServeDaemon(c.Ctx, c.Group, c.Conf)
	}, "--server-daemon")
	commands.Handle(func(c *commands.Call) error {
		return handleDisconnect(c.Ctx, c.State, c.Group.Args)
	}, "--disconnect")
}
