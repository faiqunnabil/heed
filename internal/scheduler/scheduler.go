package scheduler

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"time"
)

type Options struct {
	Immediately bool
	Jitter      float64
}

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
