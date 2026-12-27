package system

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"

	"DockSTARTer2/internal/console"
	dsexec "DockSTARTer2/internal/exec"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/paths"
	"DockSTARTer2/internal/version"
)

// AutoSetcapStartup offers, once, to give the DS2 executable CAP_CHOWN and CAP_FOWNER,
// with which it sets owners and permissions without sudo, and gives them again after an
// update. asked and enabled are the settings setcap_asked and auto_setcap, returned as
// they are to be saved: asked is set once the question was answered.
//
// It's for Linux only, and for a terminal with a user at it. applied reports whether they
// were given now. They count from the next start on, so the caller starts DS2 again.
func AutoSetcapStartup(ctx context.Context, asked, enabled, interactive bool) (newAsked, newEnabled bool, applied bool) {
	if runtime.GOOS != "linux" || !interactive {
		return asked, enabled, false
	}
	if os.Geteuid() == 0 {
		// Already root (a genuine root login, since sudo invocations are
		// demoted before this runs): CAP_CHOWN/CAP_FOWNER would be strictly
		// redundant, and asking to grant them is meaningless noise.
		return asked, enabled, false
	}
	if binaryHasFixCaps() {
		return asked, enabled, false
	}

	if enabled {
		// Opted in; the binary lost the capabilities (most likely replaced
		// by a self-update). Re-apply without asking.
		announceGrant(ctx)
		if err := applySelfCaps(ctx); err != nil {
			logger.Warn(ctx, "Failed to re-apply file capabilities: %v", err)
			logger.Warn(ctx, "Set {{|Var|}}auto_setcap = false{{[-]}} in '"+console.FormatFilePath(paths.GetConfigFilePath())+"' to stop these attempts.")
			return asked, enabled, false
		}
		return asked, enabled, true
	}
	if asked {
		// Declined previously; never ask again.
		return asked, enabled, false
	}

	// Never asked before: offer once.
	exe := selfExePath()
	if exe == "" {
		return asked, enabled, false
	}
	yes, err := promptGrant(ctx, exe)
	if err != nil {
		// Aborted (e.g. Ctrl-C): leave unasked so a future startup asks again.
		return asked, enabled, false
	}
	if !yes {
		logger.Notice(ctx, "Not granting capabilities; '{{|UserCommand|}}sudo{{[-]}}' will be used when needed. To change this later, edit {{|Var|}}auto_setcap{{[-]}} in '"+console.FormatFilePath(paths.GetConfigFilePath())+"' or run '{{|UserCommand|}}%s --setcap{{[-]}}'.", version.CommandName)
		return true, false, false
	}
	announceGrant(ctx)
	if err := applySelfCaps(ctx); err != nil {
		logger.Warn(ctx, "Failed to apply file capabilities: %v", err)
		logger.Warn(ctx, "Will retry at the next interactive startup; set {{|Var|}}auto_setcap = false{{[-]}} in '"+console.FormatFilePath(paths.GetConfigFilePath())+"' to stop.")
		return true, true, false
	}
	return true, true, true
}

var (
	errLinuxOnly    = errors.New("file capabilities are only supported on Linux")
	errNoExecutable = errors.New("cannot locate own executable")
)

func noticeGranted(ctx context.Context) {
	logger.Notice(ctx, "Capabilities {{|Var|}}CAP_CHOWN{{[-]}} and {{|Var|}}CAP_FOWNER{{[-]}} are already granted; keeping them maintained automatically.")
}

// RunSetcapCommand is --setcap: AutoSetcapStartup's question, asked even if it was
// answered before.
func RunSetcapCommand(ctx context.Context) (asked, enabled, applied bool, err error) {
	if runtime.GOOS != "linux" {
		return false, false, false, errLinuxOnly
	}
	if binaryHasFixCaps() {
		noticeGranted(ctx)
		return true, true, false, nil
	}
	exe := selfExePath()
	if exe == "" {
		return false, false, false, errNoExecutable
	}
	yes, err := promptGrant(ctx, exe)
	if err != nil {
		return false, false, false, err
	}
	if !yes {
		logger.Notice(ctx, "Not granting capabilities; '{{|UserCommand|}}sudo{{[-]}}' will be used when needed.")
		return true, false, false, nil
	}
	announceGrant(ctx)
	if err := applySelfCaps(ctx); err != nil {
		// Keep the opt-in: startup will retry, and the failure cause is
		// reported to the caller for a proper non-zero exit.
		return true, true, false, fmt.Errorf("failed to apply file capabilities: %w", err)
	}
	return true, true, true, nil
}

// EnableSetcap applies the CAP_CHOWN/CAP_FOWNER grant directly, with no
// question -- the "--config-setcap" command. Returns whether the
// capabilities were newly applied (the current process lacked them), which
// callers use to decide whether a re-exec is worthwhile for any remaining
// command-line commands.
func EnableSetcap(ctx context.Context) (applied bool, err error) {
	if runtime.GOOS != "linux" {
		return false, errLinuxOnly
	}
	if binaryHasFixCaps() {
		noticeGranted(ctx)
		return false, nil
	}
	hadCaps := hasCapChown() && hasCapFowner()
	announceGrant(ctx)
	if err := applySelfCaps(ctx); err != nil {
		return false, fmt.Errorf("failed to apply file capabilities: %w", err)
	}
	return !hadCaps, nil
}

// announceGrant logs the two-line notice shown immediately before every
// applySelfCaps call, regardless of which path triggered it (auto-startup
// grant/re-apply, --setcap, --config-setcap): what's about to happen, and
// how to turn it back off. applySelfCaps itself follows up with the actual
// "Running: sudo setcap ..." command line.
func announceGrant(ctx context.Context) {
	logger.Notice(ctx, "Granting {{|Var|}}CAP_CHOWN{{[-]}} and {{|Var|}}CAP_FOWNER{{[-]}} capabilities to {{|ApplicationName|}}%s{{[-]}}.", version.ApplicationName)
	logger.Notice(ctx, "Reapplies automatically after updates; disable with '{{|UserCommand|}}%s --config-no-setcap{{[-]}}'.", version.CommandName)
}

// DisableSetcap removes the capability grant from the binary -- the
// "--config-no-setcap" command. Removal is skipped when the on-disk binary
// doesn't carry the grant (nothing to remove, no pointless sudo prompt).
// A no-op outside Linux.
func DisableSetcap(ctx context.Context) error {
	if runtime.GOOS != "linux" {
		return nil
	}
	if !binaryHasFixCaps() {
		logger.Notice(ctx, "No file capabilities to remove.")
		return nil
	}
	exe := selfExePath()
	if exe == "" {
		return errNoExecutable
	}
	if err := dsexec.Sudo(ctx, "setcap", "-r", exe); err != nil {
		return err
	}
	logger.Notice(ctx, "File capabilities removed from '"+console.FormatFilePath(exe)+"'.")
	return nil
}

// binaryHasFixCaps reports whether the on-disk binary currently carries the
// CAP_CHOWN+CAP_FOWNER grant -- the state auto_setcap maintains. Reads the
// file's security.capability xattr rather than the process's capabilities:
// the two diverge when DS2 was launched via sudo and demoted (the setuid
// drop clears all process caps even though the file still has its grant),
// and process caps also lag when the grant was applied or removed after
// this process exec'd. Falls back to the process view only when the xattr
// can't be read at all (e.g. a filesystem without xattr support).
func binaryHasFixCaps() bool {
	exe := selfExePath()
	if exe == "" {
		return hasCapChown() && hasCapFowner()
	}
	has, err := fileHasFixCaps(exe)
	if err != nil {
		return hasCapChown() && hasCapFowner()
	}
	return has
}

// promptGrant explains the capability grant and asks for confirmation.
// QuestionPrompt auto-accepts when -y/--yes is in effect.
func promptGrant(ctx context.Context, exe string) (bool, error) {
	question := strings.Join([]string{
		"",
		fmt.Sprintf("{{|ApplicationName|}}%s{{[-]}} can be granted the Linux capabilities {{|Var|}}CAP_CHOWN{{[-]}} and {{|Var|}}CAP_FOWNER{{[-]}},", version.ApplicationName),
		"letting it fix file ownership and permissions without any '{{|UserCommand|}}sudo{{[-]}}' password prompts.",
		fmt.Sprintf("This runs '{{|UserCommand|}}sudo setcap cap_chown,cap_fowner+ep %s{{[-]}}' once now,", exe),
		"and again automatically whenever an update replaces the binary.",
		"",
		"Grant these capabilities now?",
	}, "\n")
	return console.QuestionPrompt(ctx, logger.Notice, "Grant Capabilities", question, "Y", false)
}

// applySelfCaps grants CAP_CHOWN/CAP_FOWNER to the running binary's on-disk
// file via "sudo setcap". The current process does NOT gain them (file
// capabilities are read at exec time); they apply from the next run.
func applySelfCaps(ctx context.Context) error {
	exe := selfExePath()
	if exe == "" {
		return errNoExecutable
	}
	logger.Notice(ctx, "Running: {{|RunningCommand|}}sudo setcap cap_chown,cap_fowner+ep %s{{[-]}}", exe)
	return dsexec.Sudo(ctx, "setcap", "cap_chown,cap_fowner+ep", exe)
}

func selfExePath() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return exe
}
