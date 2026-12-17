//go:build !windows

// Non-Windows stub implementation: the watchdog and service features are Windows-only.
package winsvc

import (
	"context"
	"errors"
)

const ServiceName = "NetBarGuardian"

func Install(exePath string) error { return errors.New("仅支持 Windows") }
func Remove() error                { return errors.New("仅支持 Windows") }
func Start() error                 { return errors.New("仅支持 Windows") }
func Stop() error                  { return errors.New("仅支持 Windows") }

// Run executes fn directly in the foreground on non-Windows platforms.
func Run(fn func(ctx context.Context) error) error { return fn(context.Background()) }

func LaunchInUserSession(exe string, args []string, workDir string) error {
	return errors.New("仅支持 Windows")
}
