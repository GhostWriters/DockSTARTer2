package main

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"

	"charm.land/lipgloss/v2"
	"github.com/adrg/xdg"
	"github.com/charmbracelet/colorprofile"

	"DockSTARTer2/cmd"
	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/assets"
	"DockSTARTer2/internal/basicterm"
	"DockSTARTer2/internal/boot"
	"DockSTARTer2/internal/commands"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/dockercheck"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/paths"
	"DockSTARTer2/internal/serve"
	"DockSTARTer2/internal/sessionlocks"
	"DockSTARTer2/internal/system"
	"DockSTARTer2/internal/terminals"
	"DockSTARTer2/internal/theme"
	"DockSTARTer2/internal/tui"
	"DockSTARTer2/internal/update"
	"DockSTARTer2/internal/version"
)

func main() {
	defer logger.Recover(context.Background())
	exitCode := run()
	if update.PendingReExec != nil {
		// An update, or a change of capabilities, starts the program again once
		// everything has shut down.
		exitCode = reExec(update.PendingReExec, exitCode)
	}
	os.Exit(exitCode)
}

// reExec replaces this process by args, its path and arguments. Where that can't be done,
// it runs that and returns its exit code, or exitCode if it doesn't start.
func reExec(args []string, exitCode int) int {
	ctx := context.Background()
	logger.Debug(ctx, "Re-executing: %v", args)
	err := syscall.Exec(args[0], args, os.Environ())
	logger.Debug(ctx, "Replacing the process failed: %v. Starting a new one.", err)

	child := exec.Command(args[0], args[1:]...)
	child.Stdin, child.Stdout, child.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := child.Run(); child.ProcessState == nil {
		fmt.Fprintf(os.Stderr, "Failed to re-execute: %v\n", err)
		return exitCode
	}
	return child.ProcessState.ExitCode()
}

func run() (exitCode int) {
	// NOTE: if DS2 was launched via "sudo ds2 ...", privileges were already
	// dropped back to the invoking user before main() even started --
	// internal/boot's init() (pulled in below every filesystem-touching
	// package via internal/paths) handles it, so not even package-level
	// initializers can compute paths from or write into root's home. True
	// root falls through untouched and is rejected by CheckNotRoot below.

	// Hidden elevated helper mode, invoked by DS2 on itself via sudo when it
	// lacks the privileges to fix file ownership/permissions natively (see
	// system.RunInternalFixPermissions). This child deliberately runs as
	// root: boot's demotion skips it by recognizing the same argument, and
	// it's dispatched here before CheckNotRoot, config loading, logging
	// setup, or the other-instances detection (deadlock risk if the parent
	// holds an edit lock).
	if len(os.Args) >= 2 && os.Args[1] == system.InternalFixPermissionsArg {
		return system.RunInternalFixPermissions(os.Args[2:])
	}

	// A hidden flag, always first, for the systemd unit: nothing may ask questions at
	// startup. It stays in os.Args, for the list of running instances and for starting DS2
	// again after an update; only cmd.Parse gets a copy without it.
	nonInteractive := len(os.Args) >= 2 && os.Args[1] == "--non-interactive"

	// Handle internal tool commands immediately before any startup work.
	// These are invoked by ds2 itself (e.g. restart watcher) and must be fast and silent.
	if len(os.Args) == 2 {
		switch os.Args[1] {
		case "--print-version":
			fmt.Println(version.Version)
			return 0
		case "--print-templates-version":
			fmt.Println(paths.GetTemplatesVersion())
			return 0
		}
	}

	// Initialize logger level styles to avoid import cycle (logger -> theme -> config -> logger)
	logger.LevelStyleFunc = func(tag string, label string) lipgloss.Style {
		s := theme.ConsoleSemanticStyle(tag)
		if label != "" {
			return s.SetString(label)
		}
		return s
	}

	slog.SetDefault(logger.NewLogger())
	// Send log lines to the panels of other running processes (the daemon, a local
	// TUI), so they show this run live.
	logger.StartForwarding()

	// TERM/COLORTERM often understate a terminal reached over SSH; ask the
	// terminal itself. Skipped when output isn't a terminal, so a query never
	// lands in redirected output.
	if !nonInteractive && console.IsStdoutTTY() {
		terminals.Debugf = func(format string, args ...any) {
			logger.Debug(context.Background(), format, args...)
		}
		base := console.GetPreferredProfile()
		logger.Debug(context.Background(), "Color profile from environment: %s", base)
		var p colorprofile.Profile
		var info terminals.Info
		if kind := terminals.DetectBasic(os.Getenv("TERM"), int(os.Stdin.Fd()), os.Stdin, os.Stdout, terminals.DefaultQueryTimeout); kind != basicterm.None {
			// Whatever COLORTERM says.
			basicterm.SetOwn(kind, os.Stdin.Fd())
			p, info = min(base, colorprofile.ANSI), terminals.Info{Name: kind.String()}
		} else {
			p, info = terminals.DetectProfile(base, int(os.Stdin.Fd()), os.Stdin, os.Stdout, terminals.DefaultQueryTimeout)
		}
		if p != base {
			console.SetPreferredProfile(p)
			logger.SetColorProfile(p)
		}
		if info.Name != "" {
			logger.Debug(context.Background(), "Terminal: %s, color profile %s (detected %s)", strings.TrimSpace(info.Name+" "+info.Version), p, base)
		}
	}

	// Must happen before any real work (including config loading, which can
	// create files) -- see CheckNotRoot's doc comment for why. Normal sudo
	// invocations never reach this as root anymore (demoted above); this
	// rejects true root sessions, which have no user to drop back to.
	system.CheckNotRoot(context.Background())

	// Always visible (not gated behind -v): silently continuing under a
	// different identity than the user typed would be surprising.
	if note := boot.DemotionNotice(); note != "" {
		logger.Notice(context.Background(), note)
	}

	// Fix ownership/permissions of the top-level XDG config dir itself
	// (non-recursive -- other apps' subfolders in here are none of DS2's
	// business) before the first LoadAppConfig() call below tries to create
	// its own subfolder in it. Otherwise a ~/.config owned by root (e.g.
	// left behind by an earlier root-run process) blocks that mkdir outright.
	system.TakeOwnership(context.Background(), xdg.ConfigHome)

	// The settings hold a password, so they're made private before they're read.
	system.HardenOwnPath(context.Background(), paths.GetConfigDir(), 0700)
	system.HardenOwnPath(context.Background(), paths.GetConfigFilePath(), 0600)

	// The spinner and line characters apply to the startup's log lines already.
	earlyConf := config.LoadAppConfig()
	earlyConf.Appearance.ApplyToConsole()

	// Every startup, whatever has created or last changed them.
	system.HardenOwnPath(context.Background(), paths.GetStateDir(), 0700)
	system.HardenOwnPath(context.Background(), logger.GetLogFilePath(), 0600)
	system.HardenOwnPath(context.Background(), logger.GetFatalLogFilePath(), 0600)
	system.HardenOwnPath(context.Background(), earlyConf.Server.HostKeyPath(), 0600)

	// Commands' output goes through a region that keeps the spinner under it.
	defer console.GlobalViewport.Start()()

	// Create a cancelable context
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go handleInterrupts(ctx, cancel)

	// Defer cleanup to ensure it runs even if we return early or panic
	defer cleanup()

	// The CLI's tint for the steps below. cmd.Execute activates it for each command
	// itself, so it ends before that. BeginTint holds a lock: it ends exactly once.
	endTint := sync.OnceFunc(console.BeginTint("local", "cli"))
	defer endTint()
	tui.RegisterConnTypeTints(ctx, "local", config.LoadAppConfig().Appearance.Local.AnsiColors)

	// A setcap command on the command line decides the capability setting
	// itself and may re-exec with the remaining arguments -- so both the
	// startup setcap offer AND the startup Docker probe are skipped for it
	// (the re-exec'd child repeats startup, and would duplicate any
	// warnings the parent already printed).
	setcapCmdPresent := slices.ContainsFunc(os.Args[1:], func(a string) bool {
		return a == "--setcap" || a == "--config-setcap" || a == "--config-no-setcap"
	})
	interactive := !nonInteractive && console.IsTTY() && console.IsStdoutTTY() && console.IsStdinTTY()

	// Offer/maintain the optional CAP_CHOWN/CAP_FOWNER grant on the binary
	// (lets permission fixes run without sudo; Linux + interactive startups
	// only). The user's answer is persisted so they're only ever asked once.
	// Runs before any startup work, so the folder migrations' permission
	// fixes already have the grant and the re-exec repeats nothing.
	if !setcapCmdPresent {
		conf := config.LoadAppConfig()
		asked, enabled, applied := system.AutoSetcapStartup(ctx, conf.System.SetcapAsked, conf.System.AutoSetcap, interactive)
		if asked {
			config.SaveSetcapAnswer(ctx, enabled)
		}
		// Capabilities only take effect for a program started after they're
		// granted. No command has run yet, so all of them can start over.
		if applied {
			err := update.ReExec(ctx, sessionlocks.ResolvedExePath(), os.Args[1:])
			if err == nil {
				return 0
			}
			logger.Warn(ctx, "Cannot restart to pick up the new capabilities: %v", err)
		}
	}

	// Migrate the pre-user-folder themes location (.config/dockstarter2/themes)
	// to its new home under the user-content folder
	// (.config/dockstarter2/user/themes) -- only when the new location
	// doesn't exist yet, so this never overwrites themes a user has already
	// placed at the new path.
	themesDir := paths.GetThemesDir()
	legacyThemesDir := paths.GetLegacyThemesDir()
	if !system.IsFolder(themesDir) && system.IsFolder(legacyThemesDir) {
		system.MakeFolder(ctx, filepath.Dir(themesDir), 0700)
		logger.Notice(ctx, "Moving user themes from '"+console.FormatFolderPath(legacyThemesDir)+"' to '"+console.FormatUserFolderPath(themesDir, themesDir)+"'.")
		if err := system.MoveFolder(ctx, legacyThemesDir, themesDir); err != nil {
			logger.Warn(ctx, "Failed to move themes folder to its new location: %v", err)
		}
	}

	migrateUserAppsDir(ctx)

	// A folder that sudo has moved still has its old owner, and extracting a theme into it
	// doesn't use sudo.
	system.MakeFolder(ctx, themesDir, 0700)
	system.SetPermissions(ctx, themesDir)

	// Keep the user themes folder's .TEMPLATE.ds2theme reference copy in
	// sync with the embedded one -- write it if missing, or if it's stale
	// (e.g. after a DS2 update changed the embedded template). Dot-prefixed,
	// so theme.List skips it in --theme-list/the Appearance menu (see
	// internal/theme/list.go) unless it's somehow the active selection.
	if embeddedTemplate, err := assets.GetTheme(".TEMPLATE"); err == nil {
		templatePath := filepath.Join(themesDir, ".TEMPLATE"+theme.Ext)
		existing, readErr := os.ReadFile(templatePath)
		if readErr != nil || !bytes.Equal(existing, embeddedTemplate) {
			if err := os.WriteFile(templatePath, embeddedTemplate, 0600); err != nil {
				logger.Warn(ctx, "Failed to write theme template reference: %v", err)
			} else {
				logger.Notice(ctx, "Theme template reference updated: "+console.FormatUserFilePath(paths.GetThemesDir(), templatePath))
			}
		}
	}

	userAppsDir := paths.GetUserAppsDir()
	system.MakeFolder(ctx, userAppsDir, 0700)
	system.SetPermissions(ctx, userAppsDir)
	appenv.SyncUserAppTemplateReference(ctx)

	// Register this process so other instances can see it in startup warnings.
	exePath := sessionlocks.ResolvedExePath()
	sessionlocks.Sessions.RegisterProc(exePath, version.Version, os.Args[1:])
	defer sessionlocks.Sessions.UnregisterProc()

	// Seed the installed-version file so the restart watcher always has a
	// baseline to compare against, even after a manual binary replacement.
	sessionlocks.Sessions.SeedInstalledVersion(exePath, version.Version)

	stopStartupSpinner := console.StartSpinner()

	// Most commands need the templates.
	if err := update.EnsureTemplates(ctx); err != nil {
		stopStartupSpinner()
		if ctx.Err() != nil {
			return 1
		}
		logger.FatalWithStack(ctx, "Failed to clone {{|ApplicationName|}}DockSTARTer-Templates{{[-]}} repo: %v", err)
	}

	update.CheckCurrentStatus(ctx)
	// Check for application and template updates
	update.CheckUpdates(ctx)
	// Warn if an SSH server or active session is running
	serve.CheckStartupStatus(ctx)

	stopStartupSpinner()

	// Probe the Docker daemon once at startup: warn -- never block -- if
	// it's missing, unreachable, or too old, since everything that doesn't
	// touch Docker (adding apps, editing env files, themes, ...) must keep
	// working regardless. Operations that DO need the daemon re-check and
	// hard-error at their own start (dockercheck.Require). When the
	// permission-denied cause is specifically a missing docker-group
	// membership, offer to fix it right here (interactive only).
	if !setcapCmdPresent {
		if st := dockercheck.StartupCheck(ctx); !st.OK() {
			handled := false
			if st.PermissionDenied && interactive {
				handled = system.OfferDockerGroupFix(ctx)
			}
			if !handled {
				dockercheck.LogProblem(ctx, st, false)
			}
		}
	}

	// Parse command line arguments. --non-interactive (if present) is
	// dropped only for this call -- os.Args itself keeps it, see the
	// nonInteractive comment above.
	parseArgs := os.Args[1:]
	if nonInteractive {
		parseArgs = parseArgs[1:]
	}
	groups, err := commands.Parse(parseArgs)
	if err != nil {
		logger.Error(ctx, "%v", err)
		exitCode = 1
	} else {
		endTint()
		// Hand off execution to the cmd package
		exitCode = cmd.Execute(ctx, groups)
	}
	if ctx.Err() != nil && exitCode == 0 {
		exitCode = 1
	}

	if exitCode != 0 {
		logger.Display(ctx, "{{|ApplicationName|}}%s{{[-]}} did not finish running successfully.", version.ApplicationName)
		logger.Display(ctx, "Check logs in '"+console.FormatFilePath(logger.GetLogFilePath())+"'.")
	}

	return exitCode
}

// handleInterrupts cancels the program's work at Ctrl+C, and ends it at a second one.
// What's asking a question or running a command may take the first ones for itself.
func handleInterrupts(ctx context.Context, cancel context.CancelFunc) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt)
	aborted := false
	for range signals {
		if console.HandleScopedInterrupt() {
			continue
		}
		if aborted {
			console.RestoreCursor()
			fmt.Fprintln(os.Stderr, "\nForced exit.")
			os.Exit(1)
		}
		aborted = true
		console.GlobalViewport.Deactivate()
		console.RestoreCursor()
		logger.TUIMode.Store(false)
		logger.Error(ctx, "User aborted via CTRL-C")
		cancel()
	}
}

func cleanup() {
	console.RestoreCursor()
	logger.Cleanup()
}
