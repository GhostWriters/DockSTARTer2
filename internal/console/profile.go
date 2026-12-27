package console

import (
	"os"
	"sync"

	"github.com/GhostWriters/semstyle"
	"github.com/charmbracelet/colorprofile"
	"golang.org/x/term"
)

// AlignToRefreshRate returns the multiple of refreshMs nearest to spinnerMs, so the
// spinner moves in step with the screen's repaints. A refreshMs of 0 leaves it as is.
func AlignToRefreshRate(spinnerMs, refreshMs int) int {
	if refreshMs <= 0 {
		return spinnerMs
	}
	return max((spinnerMs+refreshMs/2)/refreshMs, 1) * refreshMs
}

func init() {
	// No escape sequences in redirected output or for a terminal without colors. The
	// menus have their own output and profile.
	semstyle.RenderPolicy = func() bool {
		return IsTUIEnabled() || GetPreferredProfile() > colorprofile.Ascii
	}

	// For links to files.
	semstyle.HyperlinkEligibleFunc = func() bool { return fileLinkBlocks.Load() == 0 }

	// The recorded setting, not the config file's: loading that can render links too.
	semstyle.HyperlinkModeFunc = func() semstyle.HyperlinkMode {
		switch HyperlinksMode() {
		case "off":
			return semstyle.HyperlinkModeOff
		case "auto":
			return semstyle.HyperlinkModeAuto
		default:
			return semstyle.HyperlinkModeInline
		}
	}
}

// GetPreferredProfile returns the colors this process's own terminal can show.
func GetPreferredProfile() colorprofile.Profile {
	return semstyle.GetPreferredProfile()
}

// SetPreferredProfile sets the colors this process's own terminal can show.
func SetPreferredProfile(p colorprofile.Profile) {
	semstyle.SetPreferredProfile(p)
}

// IsTTY reports whether stderr, where log lines and the spinner go, is a terminal.
var IsTTY = sync.OnceValue(func() bool { return term.IsTerminal(int(os.Stderr.Fd())) })

// IsStdoutTTY reports whether stdout is a terminal. It can be redirected (`cmd > file`)
// while stderr isn't.
func IsStdoutTTY() bool { return term.IsTerminal(int(os.Stdout.Fd())) }

// IsStdinTTY reports whether stdin is a terminal, so a question can be answered: it
// isn't for `cmd < file`, cron or CI.
func IsStdinTTY() bool { return term.IsTerminal(int(os.Stdin.Fd())) }
