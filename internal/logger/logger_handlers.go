package logger

import (
	"context"
	"fmt"
	"io"
	"log/slog"

	"github.com/GhostWriters/semstyle"

	"DockSTARTer2/internal/console"
)

// TUIHandler redirects logs to a writer in the context or a global channel.
type TUIHandler struct {
	level  slog.Leveler
	global bool
}

// Enabled reports whether level is shown. A task box or console command
// shows the levels its session's flags pick, when it runs with them.
func (h *TUIHandler) Enabled(ctx context.Context, level slog.Level) bool {
	if !h.global {
		if f := console.SessionFlagsFrom(ctx); f != nil {
			return level >= FlagsLevel(f)
		}
	}
	return level >= h.level.Level()
}

// FlagsLevel returns the lowest level f's flags show: Debug with DEBUG,
// Info with VERBOSE, else Notice.
func FlagsLevel(f *console.SessionFlags) slog.Level {
	switch {
	case f.Debug():
		return LevelDebug
	case f.Verbose():
		return LevelInfo
	}
	return LevelNotice
}

// tuiTimeLevel returns r's time and level in the TUI's format (TIME [LEVEL] ).
// Tag names come from timestampTagName/levelTagName (logger.go), also used by
// buildConsoleStyles.
func tuiTimeLevel(r slog.Record) string {
	levelTag := "{{[-]}}"
	if name := levelTagName(r.Level); name != "" {
		levelTag = "{{|" + name + "|}}"
	}
	return fmt.Sprintf("{{|%s|}}%s{{[-]}} %s[%s]{{[-]}} ", timestampTagName, r.Time.Format("2006-01-02 15:04:05"), levelTag, FormatLevel(r.Level))
}

// tuiLogLine returns r as a log panel line: both versions, for each panel to pick
// by its session's setting.
func tuiLogLine(r slog.Record) LogLine {
	timeLevel := tuiTimeLevel(r)
	line := LogLine{Text: timeLevel + r.Message}
	if ascii := recordMessage(r, false); ascii != r.Message {
		line.ASCII = timeLevel + ascii
	}
	return line
}

func (h *TUIHandler) Handle(ctx context.Context, r slog.Record) error {
	if h.global {
		// Skip the broadcast when a panel writer is active — the panel already
		// receives lines via its output queue, so publishLogLine would double-log.
		// Program box writers use TUIWriterKey only (no PanelWriterKey), so they
		// still reach subscribers via publishLogLine.
		if ctx.Value(console.PanelWriterKey) != nil {
			return nil
		}
		publishLogLine(tuiLogLine(r))
	} else {
		if w, ok := ctx.Value(console.TUIWriterKey).(io.Writer); ok {
			if !isSuppressed(ctx, w) {
				fmt.Fprintln(console.StyledWriter(w), tuiTimeLevel(r)+recordMessage(r, console.LineCharactersFor(console.ConnTypeFromContext(ctx))))
			}
		}
	}

	return nil
}

func (h *TUIHandler) WithAttrs(attrs []slog.Attr) slog.Handler { return h }
func (h *TUIHandler) WithGroup(name string) slog.Handler       { return h }

// FanoutHandler broadcasts records to multiple handlers
type FanoutHandler struct {
	handlers []slog.Handler
}

func (h *FanoutHandler) Enabled(ctx context.Context, level slog.Level) bool {
	for _, handler := range h.handlers {
		if handler.Enabled(ctx, level) {
			return true
		}
	}
	return false
}

func (h *FanoutHandler) Handle(ctx context.Context, r slog.Record) error {
	var errs []error
	for _, handler := range h.handlers {
		if handler.Enabled(ctx, r.Level) {
			if err := handler.Handle(ctx, r); err != nil {
				errs = append(errs, err)
			}
		}
	}
	if len(errs) > 0 {
		return errs[0]
	}
	return nil
}

func (h *FanoutHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	newHandlers := make([]slog.Handler, len(h.handlers))
	for i, handler := range h.handlers {
		newHandlers[i] = handler.WithAttrs(attrs)
	}
	return &FanoutHandler{handlers: newHandlers}
}

func (h *FanoutHandler) WithGroup(name string) slog.Handler {
	newHandlers := make([]slog.Handler, len(h.handlers))
	for i, handler := range h.handlers {
		newHandlers[i] = handler.WithGroup(name)
	}
	return &FanoutHandler{handlers: newHandlers}
}

// TagProcessorHandler processes custom tags and ANSI codes before passing to the base handler
type TagProcessorHandler struct {
	base          slog.Handler
	mode          string    // "ansi", "strip", or "tui"
	consoleWriter io.Writer // set for "ansi" handlers; used to match suppressWriterKey
}

func (h *TagProcessorHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.base.Enabled(ctx, level)
}

func (h *TagProcessorHandler) Handle(ctx context.Context, r slog.Record) error {
	// Suppress console output in TUI mode or file-only context (ansi mode is for console)
	// EXCEPT for LevelFatal, which must always be visible.
	if h.mode == "ansi" && r.Level < LevelFatal {
		if TUIMode {
			return nil
		}
		// Suppress console when this command has a TUI writer (running inside a program box).
		// Do NOT suppress globally when IsTUIEnabled() — console panel commands have no TUI
		// writer on their context and rely on stdout reaching the panel's pipe scanner.
		if ctx.Value(console.TUIWriterKey) != nil {
			return nil
		}
		if isSuppressed(ctx, h.consoleWriter) || isSuppressed(ctx, currentConsoleWriter) {
			return nil
		}
	}

	// Resolve message (it contains raw tags). The file takes a record's version
	// without line characters, the console the one its line characters setting picks.
	msg := recordMessage(r, h.mode != "strip" && console.LineCharactersFor(console.ConnTypeFromContext(ctx)))

	// Process based on mode
	switch h.mode {
	case "ansi":
		// A message that reaches the terminal while the TUI runs (a fatal
		// error) has its tint placeholders filled in with the CLI's tint.
		// Its colors follow the detected profile.
		msg = console.ForTerminal(semstyle.ToANSI(msg))
	case "strip":
		msg = console.Unliteral(semstyle.ToPlain(msg))
	}

	// Create new record with processed message
	newR := slog.NewRecord(r.Time, r.Level, msg, r.PC)
	r.Attrs(func(a slog.Attr) bool {
		if a.Key != asciiAttr {
			newR.AddAttrs(a)
		}
		return true
	})

	if h.mode == "ansi" {
		// Hold termMu across rebuild+clear+write+show so the spinner
		// goroutine cannot interleave between these steps.
		console.LockTerminal()
		// consoleLogger's own [LEVEL]/timestamp styles (see
		// buildConsoleStyles) are baked lipgloss.Style values, not
		// re-resolved on their own the way msg is (fresh on every call,
		// above) -- rebuild them right before this render so they always
		// reflect whatever tint is active *now*, not whatever was active
		// whenever they last happened to be (re)built. Cheap enough (~7
		// styles) to do unconditionally per line rather than track every
		// place the tint can change and remember to invalidate. Done under
		// termMu, same reason as the rest of this block: an interleaved
		// SetStyles from a concurrent "ansi" log call must never land
		// between this rebuild and h.base.Handle actually using it.
		if consoleLogger != nil {
			consoleLogger.SetStyles(buildConsoleStyles())
		}
		console.ClearSpinnerLine()
		err := h.base.Handle(ctx, newR)
		console.ShowSpinnerFrame()
		console.UnlockTerminal()
		return err
	}
	return h.base.Handle(ctx, newR)
}

func (h *TagProcessorHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &TagProcessorHandler{base: h.base.WithAttrs(attrs), mode: h.mode, consoleWriter: h.consoleWriter}
}

func (h *TagProcessorHandler) WithGroup(name string) slog.Handler {
	return &TagProcessorHandler{base: h.base.WithGroup(name), mode: h.mode, consoleWriter: h.consoleWriter}
}
