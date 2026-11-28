// Package spinner shows a terminal spinner on the bottom line of the terminal
// while a function runs. Output written to stdout and stderr during the call
// (by Go code, the log package or child processes) keeps being shown above
// the spinner. When the function returns the spinner line is removed.
//
// The package never installs signal handlers and never puts the terminal into
// raw mode, so SIGINT (Ctrl+C) and other signals reach the calling program
// exactly as they would without the spinner.
package spinner

import (
	"sync/atomic"
	"time"
)

// Braille is the default spinner animation, as used by docker compose.
var Braille = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

const (
	defaultInterval = 80 * time.Millisecond
	// partialFlushAfter is how long an incomplete output line (no trailing
	// newline) is held back before it is printed on its own line.
	partialFlushAfter = 100 * time.Millisecond
	// drainTimeout bounds how long Run waits for captured output after fn
	// returns. It only matters if fn left behind a process that still holds
	// the captured stdout/stderr open.
	drainTimeout = 500 * time.Millisecond
)

type config struct {
	frames   []string
	interval time.Duration
	okMsg    string
	failMsg  string
}

// Option configures Run.
type Option func(*config)

// WithFrames sets the animation frames. An empty slice is ignored.
func WithFrames(frames []string) Option {
	return func(c *config) {
		if len(frames) > 0 {
			c.frames = append([]string(nil), frames...)
		}
	}
}

// WithInterval sets the time between animation frames. Non-positive values
// are ignored.
func WithInterval(d time.Duration) Option {
	return func(c *config) {
		if d > 0 {
			c.interval = d
		}
	}
}

// WithFinalMessage sets lines printed to stderr after the spinner has been
// removed: ok if fn returned nil, fail if it returned an error. An empty
// string prints nothing. Nothing is printed if fn panics.
func WithFinalMessage(ok, fail string) Option {
	return func(c *config) {
		c.okMsg = ok
		c.failMsg = fail
	}
}

var active atomic.Bool

// Run calls fn while showing message next to an animated spinner on the
// bottom line of the terminal, and returns fn's error unchanged.
//
// The spinner is only shown when stderr is a terminal; otherwise fn is simply
// called. A Run nested inside another Run's fn just calls fn. If fn panics,
// the terminal is restored before the panic continues.
func Run(message string, fn func() error, opts ...Option) error {
	cfg := config{frames: Braille, interval: defaultInterval}
	for _, o := range opts {
		o(&cfg)
	}

	if !active.CompareAndSwap(false, true) {
		return fn()
	}
	defer active.Store(false)

	return run(message, fn, &cfg)
}
