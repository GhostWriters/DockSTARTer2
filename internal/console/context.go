package console

import (
	"context"
	"io"

	tea "charm.land/bubbletea/v2"
)

type contextKey string

// TUIWriterKey is the context key for the TUI writer.
const TUIWriterKey contextKey = "tui_writer"

// PanelWriterKey marks a TUI writer that feeds the console panel scanner.
// When present, the global log handler suppresses logLineCh to avoid
// double-logging (the panel already receives lines via the pipe scanner).
const PanelWriterKey contextKey = "panel_writer"

// WithTUIWriter returns a new context with a TUI writer attached.
func WithTUIWriter(ctx context.Context, w io.Writer) context.Context {
	return context.WithValue(ctx, TUIWriterKey, w)
}

// WithPanelWriter attaches a TUI writer and marks it as a panel writer.
func WithPanelWriter(ctx context.Context, w io.Writer) context.Context {
	ctx = context.WithValue(ctx, TUIWriterKey, w)
	return context.WithValue(ctx, PanelWriterKey, struct{}{})
}

// confirmFuncKey is the context key for a session-scoped confirm callback.
type confirmFuncKey struct{}

// WithConfirmFunc attaches a session-scoped Yes/No confirm callback to ctx.
// QuestionPrompt prefers this over the global TUIConfirm var, which is
// shared process-wide and can point at the wrong (or an already-exited)
// session in a server-daemon process serving multiple concurrent sessions.
func WithConfirmFunc(ctx context.Context, fn func(title, question string, defaultYes bool) bool) context.Context {
	return context.WithValue(ctx, confirmFuncKey{}, fn)
}

// ConfirmFuncFromContext returns the session-scoped confirm callback attached
// via WithConfirmFunc, or nil if none is present.
func ConfirmFuncFromContext(ctx context.Context) func(title, question string, defaultYes bool) bool {
	fn, _ := ctx.Value(confirmFuncKey{}).(func(title, question string, defaultYes bool) bool)
	return fn
}

// promptFuncKey is the context key for a session-scoped text-prompt callback.
type promptFuncKey struct{}

// WithPromptFunc attaches a session-scoped text-prompt callback to ctx.
// TextPrompt prefers this over the global TUIPrompt var, for the same reason
// QuestionPrompt prefers WithConfirmFunc over TUIConfirm (see its doc comment).
func WithPromptFunc(ctx context.Context, fn PromptFunc) context.Context {
	return context.WithValue(ctx, promptFuncKey{}, fn)
}

// PromptFuncFromContext returns the session-scoped prompt callback attached
// via WithPromptFunc, or nil if none is present.
func PromptFuncFromContext(ctx context.Context) PromptFunc {
	fn, _ := ctx.Value(promptFuncKey{}).(PromptFunc)
	return fn
}

// sendFuncKey is the context key for a session-scoped tea.Msg delivery callback.
type sendFuncKey struct{}

// WithSendFunc attaches a session-scoped message-delivery callback to ctx --
// for code that needs to deliver a tea.Msg back to the session that
// triggered it (e.g. from a background goroutine), instead of the
// process-wide global program var, which can point at the wrong (or an
// already-exited) session in a server-daemon process serving multiple
// concurrent sessions.
func WithSendFunc(ctx context.Context, fn func(tea.Msg)) context.Context {
	return context.WithValue(ctx, sendFuncKey{}, fn)
}

// SendFuncFromContext returns the session-scoped send callback attached via
// WithSendFunc, or nil if none is present.
func SendFuncFromContext(ctx context.Context) func(tea.Msg) {
	fn, _ := ctx.Value(sendFuncKey{}).(func(tea.Msg))
	return fn
}

// replaceOutputFuncKey is the context key for a session-scoped live
// output-replacement callback (e.g. compose progress lines).
type replaceOutputFuncKey struct{}

// WithReplaceOutputFunc attaches a session-scoped output-replacement
// callback to ctx. Typed as func([]string) rather than reusing WithSendFunc
// so packages that only need this (e.g. internal/compose) don't have to
// depend on tea.Msg or construct a displayengine.ReplaceOutputMsg
// themselves -- internal/compose is imported by internal/commands, which
// internal/displayengine already imports, so compose importing displayengine
// (or bubbletea's tea.Msg-typed callback) directly would cycle. Prefer this
// over the global console.ReplaceOutputLinesFn, for the same reason
// WithSendFunc is preferred over the global program var.
func WithReplaceOutputFunc(ctx context.Context, fn func([]string)) context.Context {
	return context.WithValue(ctx, replaceOutputFuncKey{}, fn)
}

// ReplaceOutputFuncFromContext returns the session-scoped output-replacement
// callback attached via WithReplaceOutputFunc, or nil if none is present.
func ReplaceOutputFuncFromContext(ctx context.Context) func([]string) {
	fn, _ := ctx.Value(replaceOutputFuncKey{}).(func([]string))
	return fn
}

// followModeKey is the context key marking a task that never returns on its
// own (e.g. --logs -F's live-following stream) -- ProgramBoxModel checks
// this to show its OK button immediately instead of waiting for the task to
// finish, and to cancel the task's context when OK/Esc closes the dialog
// early rather than leaving it running unattended in the background.
type followModeKey struct{}

// WithFollowMode marks ctx as belonging to a never-returns-on-its-own task.
func WithFollowMode(ctx context.Context) context.Context {
	return context.WithValue(ctx, followModeKey{}, true)
}

// IsFollowMode reports whether ctx was marked via WithFollowMode.
func IsFollowMode(ctx context.Context) bool {
	v, _ := ctx.Value(followModeKey{}).(bool)
	return v
}

// IsTUI returns true if the context has a TUI writer attached or TUI mode is globally enabled.
func IsTUI(ctx context.Context) bool {
	return ctx.Value(TUIWriterKey) != nil || IsTUIEnabled()
}

// GetTUIWriter returns the TUI writer from the context if it exists.
func GetTUIWriter(ctx context.Context) io.Writer {
	if w, ok := ctx.Value(TUIWriterKey).(io.Writer); ok {
		return w
	}
	return nil
}

// StyledWriter returns w's writer for text with style tags to read, or w itself
// for a writer without one. A TUI writer shows what's written to it as it is.
func StyledWriter(w io.Writer) io.Writer {
	if s, ok := w.(interface{ Styled() io.Writer }); ok {
		return s.Styled()
	}
	return w
}

// ReplaceOutputLinesFn is set by the tui package to send a replaceOutputMsg to
// the running program. compose calls this to do live in-place updates inside the
// program box without cursor-movement ANSI sequences.
var ReplaceOutputLinesFn func([]string)

// OutputContentWidthFn is set by the tui package to report the current content width
// (in columns) of the active output viewport — the program box or the console panel.
// compose calls this to size proportional progress bars to the viewport rather than the
// raw terminal width. Returns 0 if no TUI viewport is active (fall back to terminal width).
var OutputContentWidthFn func() int
