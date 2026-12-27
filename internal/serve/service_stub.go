//go:build !linux && !darwin

package serve

import (
	"context"
	"errors"
)

var errNoServices = errors.New("service management is not supported on this platform")

// InstallService is not supported on this platform.
func InstallService(context.Context, string, int, int) error { return errNoServices }

// UninstallService is not supported on this platform.
func UninstallService(context.Context) error { return errNoServices }

// EnableService is not supported on this platform.
func EnableService(context.Context) error { return errNoServices }

// DisableService is not supported on this platform.
func DisableService(context.Context) error { return errNoServices }

// ServiceInstalled always returns false on unsupported platforms.
func ServiceInstalled() (bool, error) { return false, nil }

// ServiceEnabled always returns false on unsupported platforms.
func ServiceEnabled() bool { return false }
