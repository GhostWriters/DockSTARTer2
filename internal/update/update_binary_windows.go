//go:build windows

package update

import (
	"context"
	"errors"
)

// SelfUpdate isn't supported on Windows, which has no releases.
func SelfUpdate(_ context.Context, _, _ bool, _ string, _ []string) error {
	return errors.New("self-update is not supported on Windows")
}

// ReExec isn't supported on Windows, which can't replace a running process.
func ReExec(_ context.Context, _ string, _ []string) error {
	return errors.New("restarting is not supported on Windows")
}
