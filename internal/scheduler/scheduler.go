// Package scheduler runs periodic jobs.
package scheduler

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"time"
)

// Options tune Every.
type Options struct {
	// Immediately runs the job once before the first interval elapses.
	Immediately bool
	// Jitter randomises each interval by ±Jitter (0.1 = ±10%). It spreads
	// load so many self-hosted bots do not hit the same server at the same second.
	Jitter float64
}

// Every runs fn every interval until ctx is cancelled. It blocks, so callers
// usually run it in a goroutine. Errors and panics of fn are logged and never
// stop the loop. Runs never overlap: the next interval starts after fn returns.
func Every(ctx context.Context, name string, interval time.Duration, opt Options,
	fn func(context.Context) error, log *slog.Logger) {
	if log == nil {
		log = slog.Default()
	}
	run := func() {
		defer func() {
			if r := recover(); r != nil {
				log.Error("job panicked", "job", name, "panic", fmt.Sprint(r))
			}
		}()
		if err := fn(ctx); err != nil && ctx.Err() == nil {
			log.Warn("job failed", "job", name, "error", err)
		}
	}

	if opt.Immediately && ctx.Err() == nil {
		run()
	}
	for {
		d := interval
		if opt.Jitter > 0 {
			d = time.Duration(float64(interval) * (1 + opt.Jitter*(2*rand.Float64()-1)))
		}
		timer := time.NewTimer(d)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
			run()
		}
	}
}
