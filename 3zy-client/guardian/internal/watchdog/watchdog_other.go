//go:build !windows

// Non-Windows stub: the watchdog is a no-op.
package watchdog

import (
	"context"
	"time"
)

type Target struct {
	Name string
	Exe  string
	Dir  string
	GUI  bool
}

type Status struct {
	Name        string `json:"name"`
	Exe         string `json:"exe"`
	Running     bool   `json:"running"`
	Restarts    int    `json:"restarts"`
	Suspended   bool   `json:"suspended"`
	LastRestart string `json:"last_restart,omitempty"`
	LastError   string `json:"last_error,omitempty"`
}

type Watchdog struct{}

func New(interval time.Duration, maxRestarts int, window time.Duration) *Watchdog {
	return &Watchdog{}
}

func (w *Watchdog) Add(t Target)                         {}
func (w *Watchdog) SetSessionLaunch(on bool)             {}
func (w *Watchdog) OnGiveUp(fn func(t Target, s string)) {}
func (w *Watchdog) Run(ctx context.Context)              {}
func (w *Watchdog) Status() []Status                     { return nil }
