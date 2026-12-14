package console

import (
	"context"
	"fmt"
	"strings"
	"sync"
)

// SessionFlags are one TUI session's flags: YES, FORCE, DEBUG and the
// verbosity level. They start as the flags DS2 was started with and change
// for that session only. A task reads them while the session changes them,
// so they're safe for concurrent use. A nil *SessionFlags reads as the
// process's own flags (the Global* variables).
type SessionFlags struct {
	mu                sync.RWMutex
	yes, force, debug bool
	verbose           int
}

// NewSessionFlags returns flags starting as the ones DS2 was started with.
func NewSessionFlags() *SessionFlags {
	return &SessionFlags{yes: GlobalYes, force: GlobalForce, debug: GlobalDebug, verbose: GlobalVerbose}
}

// Copy returns flags with f's values, to change without changing f.
func (f *SessionFlags) Copy() *SessionFlags {
	c := &SessionFlags{}
	c.Set(f.AssumeYes(), f.Force(), f.Debug(), f.VerboseLevel())
	return c
}

// Set changes all four flags at once.
func (f *SessionFlags) Set(yes, force, debug bool, verbose int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.yes, f.force, f.debug, f.verbose = yes, force, debug, max(verbose, 0)
}

// AssumeYes reports whether YES is on.
func (f *SessionFlags) AssumeYes() bool {
	if f == nil {
		return GlobalYes
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.yes
}

// Force reports whether FORCE is on.
func (f *SessionFlags) Force() bool {
	if f == nil {
		return GlobalForce
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.force
}

// Debug reports whether DEBUG is on.
func (f *SessionFlags) Debug() bool {
	if f == nil {
		return GlobalDebug
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.debug
}

// VerboseLevel returns the verbosity level, 0 when VERBOSE is off.
func (f *SessionFlags) VerboseLevel() int {
	if f == nil {
		return GlobalVerbose
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.verbose
}

// Verbose reports whether VERBOSE is on at any level.
func (f *SessionFlags) Verbose() bool { return f.VerboseLevel() > 0 }

// sessionFlagsKey is the context key for a session's flags.
type sessionFlagsKey struct{}

// WithSessionFlags attaches a session's flags to ctx, so what runs with it
// reads that session's flags.
func WithSessionFlags(ctx context.Context, f *SessionFlags) context.Context {
	return context.WithValue(ctx, sessionFlagsKey{}, f)
}

// SessionFlagsFrom returns the flags attached to ctx, or nil (the process's
// own flags) when none are.
func SessionFlagsFrom(ctx context.Context) *SessionFlags {
	if ctx == nil {
		return nil
	}
	f, _ := ctx.Value(sessionFlagsKey{}).(*SessionFlags)
	return f
}

// AssumeYesFor reports whether YES is on for what runs with ctx.
func AssumeYesFor(ctx context.Context) bool { return SessionFlagsFrom(ctx).AssumeYes() }

// ForceFor reports whether FORCE is on for what runs with ctx.
func ForceFor(ctx context.Context) bool { return SessionFlagsFrom(ctx).Force() }

// VerboseLevelFor returns the verbosity level for what runs with ctx.
func VerboseLevelFor(ctx context.Context) int { return SessionFlagsFrom(ctx).VerboseLevel() }

// FlagsMark stands in a command line for the flags it runs with, until the
// session it runs in is known (ExpandFlagsMark).
const FlagsMark = "\x00flags\x00"

// ExpandFlagsMark puts f's flags where s has FlagsMark, each after a space:
// " --verbose --debug", or nothing when none are on.
func ExpandFlagsMark(s string, f *SessionFlags) string {
	if !strings.Contains(s, FlagsMark) {
		return s
	}
	var parts []string
	switch level := f.VerboseLevel(); {
	case level == 1:
		parts = append(parts, "--verbose")
	case level > 1:
		parts = append(parts, fmt.Sprintf("--verbose=%d", level))
	}
	if f.Debug() {
		parts = append(parts, "--debug")
	}
	if f.Force() {
		parts = append(parts, "--force")
	}
	if f.AssumeYes() {
		parts = append(parts, "--yes")
	}
	flags := ""
	if len(parts) > 0 {
		flags = " " + strings.Join(parts, " ")
	}
	return strings.ReplaceAll(s, FlagsMark, flags)
}
