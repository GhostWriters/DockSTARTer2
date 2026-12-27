package logger

import (
	"context"
	"reflect"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/console"
)

// Recover traps panics and displays them using FatalWithStack.
// Usage: defer logger.Recover(ctx)
func Recover(ctx context.Context) {
	if r := recover(); r != nil {
		// Suppress further panics during recovery
		defer func() {
			_ = recover()
		}()

		// Restore terminal if TUI was running
		if console.TUIEmergencyShutdown != nil {
			console.TUIEmergencyShutdown()
		} else if console.TUIShutdown != nil {
			console.TUIShutdown()
		}
		console.SetTUIEnabled(false)

		// Display as a fatal error with stack trace
		// We skip 2 frames: Recover + runtime.panic
		FatalWithStackSkip(ctx, 2, "panic: %v", r)
	}
}

// RecoverTUI wraps cmd, and the commands it batches or runs in sequence, so that a
// panic in one gives the terminal back and is shown as a fatal error.
func RecoverTUI(ctx context.Context, cmd tea.Cmd) tea.Cmd {
	if cmd == nil {
		return nil
	}
	return func() tea.Msg {
		defer Recover(ctx)
		msg := cmd()
		// What Batch and Sequence return is a slice of commands, Sequence's of a
		// type of its own.
		cmds := reflect.ValueOf(msg)
		if !cmds.IsValid() || cmds.Kind() != reflect.Slice || cmds.Type().Elem() != reflect.TypeFor[tea.Cmd]() {
			return msg
		}
		wrapped := reflect.MakeSlice(cmds.Type(), cmds.Len(), cmds.Len())
		for i := range cmds.Len() {
			wrapped.Index(i).Set(reflect.ValueOf(RecoverTUI(ctx, cmds.Index(i).Interface().(tea.Cmd))))
		}
		return wrapped.Interface()
	}
}
