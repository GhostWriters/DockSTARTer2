package console

import (
	"context"
	"io"

	tea "charm.land/bubbletea/v2"
)

type contextKey string

// TUIWriterKey is the context key for the TUI writer.
const TUIWriterKey contextKey = "tui_writer"

// PanelWriterKey marks a TUI writer that's a log panel's. Log lines that go to it aren't
// sent to the panels as other log lines are.
const PanelWriterKey contextKey = "panel_writer"

// WithTUIWriter returns a new context with a TUI writer attached, which isn't a
// panel's (see WithPanelWriter) even when ctx's is.
func WithTUIWriter(ctx context.Context, w io.Writer) context.Context {
	return context.WithValue(context.WithValue(ctx, TUIWriterKey, w), PanelWriterKey, nil)
}

// WithPanelWriter attaches a TUI writer and marks it as a panel writer.
func WithPanelWriter(ctx context.Context, w io.Writer) context.Context {
	ctx = context.WithValue(ctx, TUIWriterKey, w)
	return context.WithValue(ctx, PanelWriterKey, struct{}{})
}

type confirmFuncKey struct{}

// WithConfirmFunc attaches what asks a yes or no question in the session ctx's work was
// started in (see QuestionPrompt).
func WithConfirmFunc(ctx context.Context, fn ConfirmFunc) context.Context {
	return context.WithValue(ctx, confirmFuncKey{}, fn)
}

// ConfirmFuncFromContext returns what WithConfirmFunc attached, or nil.
func ConfirmFuncFromContext(ctx context.Context) ConfirmFunc {
	fn, _ := ctx.Value(confirmFuncKey{}).(ConfirmFunc)
	return fn
}

type promptFuncKey struct{}

// WithPromptFunc attaches what asks for text in the session ctx's work was started in
// (see TextPrompt).
func WithPromptFunc(ctx context.Context, fn PromptFunc) context.Context {
	return context.WithValue(ctx, promptFuncKey{}, fn)
}

// PromptFuncFromContext returns what WithPromptFunc attached, or nil.
func PromptFuncFromContext(ctx context.Context) PromptFunc {
	fn, _ := ctx.Value(promptFuncKey{}).(PromptFunc)
	return fn
}

type sendFuncKey struct{}

// WithSendFunc attaches the callback that gives a message to the session ctx's work
// was started in.
func WithSendFunc(ctx context.Context, fn func(tea.Msg)) context.Context {
	return context.WithValue(ctx, sendFuncKey{}, fn)
}

// SendFuncFromContext returns what WithSendFunc attached, or nil.
func SendFuncFromContext(ctx context.Context) func(tea.Msg) {
	fn, _ := ctx.Value(sendFuncKey{}).(func(tea.Msg))
	return fn
}

type replaceOutputFuncKey struct{}

// WithReplaceOutputFunc attaches the callback that replaces the live output of
// ctx's work, such as compose's progress, by new lines where it's shown.
func WithReplaceOutputFunc(ctx context.Context, fn func([]string)) context.Context {
	return context.WithValue(ctx, replaceOutputFuncKey{}, fn)
}

// ReplaceOutputFuncFromContext returns what WithReplaceOutputFunc attached, or nil.
func ReplaceOutputFuncFromContext(ctx context.Context) func([]string) {
	fn, _ := ctx.Value(replaceOutputFuncKey{}).(func([]string))
	return fn
}

type followModeKey struct{}

// WithFollowMode marks ctx as that of a task that runs until it's canceled, such as
// --logs -F. Its program box can be closed at any time, which cancels it.
func WithFollowMode(ctx context.Context) context.Context {
	return context.WithValue(ctx, followModeKey{}, true)
}

// IsFollowMode reports whether ctx was marked via WithFollowMode.
func IsFollowMode(ctx context.Context) bool {
	v, _ := ctx.Value(followModeKey{}).(bool)
	return v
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

type outputWidthKey struct{}

// WithOutputWidth attaches a callback that tells how many columns there are for the
// output of ctx's work where it's shown, 0 when that isn't known yet.
func WithOutputWidth(ctx context.Context, width func() int) context.Context {
	return context.WithValue(ctx, outputWidthKey{}, width)
}

// OutputWidth returns how many columns there are for the output of ctx's work, 0
// when it isn't shown in the menus.
func OutputWidth(ctx context.Context) int {
	if width, ok := ctx.Value(outputWidthKey{}).(func() int); ok {
		return width()
	}
	return 0
}
