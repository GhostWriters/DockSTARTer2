// Package exec runs commands with sudo.
package exec

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"time"

	"DockSTARTer2/internal/console"
)

// Sudo runs a command with sudo, which may ask for a password (see
// sudoCommand). If the command fails, the error is what it printed to stderr.
func Sudo(ctx context.Context, command string, args ...string) error {
	cmd, asks, err := sudoCommand(ctx, command, args...)
	if err != nil {
		return err
	}
	if asks {
		console.PauseSpinner()
		defer console.ResumeSpinner()
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return errors.New(msg)
		}
		return err
	}
	return nil
}

// passwordOptions have sudo read the password from its input, without writing a
// prompt of its own to stderr.
var passwordOptions = []string{"-S", "-p", ""}

// NeedsPassword reports whether sudo wants a password, not counting one it may
// still remember.
func NeedsPassword(ctx context.Context) (bool, error) {
	if runtime.GOOS == "windows" {
		return true, nil // there's no sudo like it
	}
	err := WithoutPassword(ctx, "true").Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return true, nil
	}
	return false, err
}

// CheckPassword returns an error unless sudo takes password, whatever it still
// remembers of an earlier one.
func CheckPassword(ctx context.Context, password string) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	err := WithPassword(ctx, password, "-v").Run()
	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.As(err, &exit):
		return errors.New("sudo: authentication failed")
	}
	return err
}

// WithPassword returns args as a command to run with sudo, which gets password for
// it, whatever it still remembers of an earlier one. It has no terminal to ask in,
// or to take over from the menus. Options for sudo itself go before the command.
func WithPassword(ctx context.Context, password string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "sudo", slices.Concat([]string{"-k"}, passwordOptions, args)...)
	cmd.Stdin = strings.NewReader(password + "\n")
	detach(cmd)
	return cmd
}

// WithoutPassword is WithPassword for when sudo needs none (see NeedsPassword). It
// fails if it does.
func WithoutPassword(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "sudo", slices.Concat([]string{"-k", "-n"}, args)...)
	detach(cmd)
	return cmd
}

// sudoCommand prepares an exec.Cmd that runs the given command with elevated privileges using sudo.
// It checks if sudo requires a password, prompts the user in a TUI dialog if there is one,
// and securely passes the password to sudo via standard input. asks reports that
// sudo will ask for it itself, in the terminal.
func sudoCommand(ctx context.Context, command string, args ...string) (cmd *exec.Cmd, asks bool, err error) {
	run := func(options ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "sudo", slices.Concat(options, []string{command}, args)...)
	}

	// Always pre-check with "sudo -n true" (non-interactive: succeeds only if
	// a cached credential covers this, never prompts) before ever considering
	// a real sudo invocation. If that fails, a password is genuinely needed:
	// prompt via TUI if one is available, let sudo prompt natively on a real
	// terminal, or fail fast rather than risk blocking on a password prompt
	// nobody can answer (e.g. an unattended --server-daemon run).
	if exec.CommandContext(ctx, "sudo", "-n", "true").Run() == nil {
		return run(), false, nil
	}
	if console.TUIPrompt == nil {
		if !console.IsTTY() || !console.IsStdoutTTY() || !console.IsStdinTTY() {
			return nil, false, errors.New("sudo requires a password and no prompt is available (unattended context)")
		}
		return run(), true, nil
	}

	fullCmd := strings.Join(append([]string{command}, args...), " ")
	const maxAttempts = 3
	for attempt := range maxAttempts {
		title := "{{|TitleQuestion|}}Sudo Password Required{{[-]}}"
		if attempt > 0 {
			title = "{{|TitleError|}}Incorrect Password — Try Again{{[-]}}"
		}
		password, err := console.TextPrompt(ctx, func(context.Context, any, ...any) {}, title, console.Literal(fullCmd), true, console.PromptValue{})
		if err != nil {
			return nil, false, fmt.Errorf("sudo prompt canceled: %w", err)
		}
		// Validate the password before building the real command. sudo then
		// remembers it for the next one.
		validateCmd := exec.CommandContext(ctx, "sudo", append(slices.Clone(passwordOptions), "-v")...)
		validateCmd.Stdin = strings.NewReader(password + "\n")
		if validateCmd.Run() == nil {
			cmd := run(passwordOptions...)
			cmd.Stdin = strings.NewReader(password + "\n")
			return cmd, false, nil
		}
	}
	return nil, false, fmt.Errorf("sudo: authentication failed after %d attempts", maxAttempts)
}
