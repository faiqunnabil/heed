package scheduler_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"ubot/internal/scheduler"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func runUntil(t *testing.T, n int32, opt scheduler.Options, fn func(context.Context, int32) error) int32 {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var calls atomic.Int32
	done := make(chan struct{})
	go func() {
		defer close(done)
		scheduler.Every(ctx, "test", 5*time.Millisecond, opt, func(c context.Context) error {
			k := calls.Add(1)
			if k >= n {
				cancel()
			}
			return fn(c, k)
		}, quiet)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("scheduler did not stop after cancel")
	}
	return calls.Load()
}

func TestEveryRunsRepeatedlyAndStops(t *testing.T) {
	got := runUntil(t, 3, scheduler.Options{Jitter: 0.5}, func(context.Context, int32) error { return nil })
	if got < 3 {
		t.Fatalf("calls = %d, want >= 3", got)
	}
}

func TestEveryImmediately(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var calls atomic.Int32
	done := make(chan struct{})
	go func() {
		defer close(done)
		scheduler.Every(ctx, "test", time.Hour, scheduler.Options{Immediately: true}, func(context.Context) error {
			calls.Add(1)
			cancel()
			return nil
		}, quiet)
	}()
	<-done
	if calls.Load() != 1 {
		t.Fatalf("calls = %d, want 1", calls.Load())
	}
}

func TestEverySurvivesErrorsAndPanics(t *testing.T) {
	got := runUntil(t, 4, scheduler.Options{}, func(_ context.Context, k int32) error {
		switch k {
		case 1:
			return errors.New("transient")
		case 2:
			panic("bug")
		}
		return nil
	})
	if got < 4 {
		t.Fatalf("scheduler stopped early after an error or panic: calls = %d", got)
	}
}

func TestEveryDoesNotRunWhenAlreadyCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var calls atomic.Int32
	scheduler.Every(ctx, "test", time.Hour, scheduler.Options{Immediately: true}, func(context.Context) error {
		calls.Add(1)
		return nil
	}, quiet)
	if calls.Load() != 0 {
		t.Fatalf("calls = %d, want 0", calls.Load())
	}
}
