package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"heed/internal/clock"
	"heed/internal/ports"
	"heed/internal/reminder"
)

type Reminders struct {
	repo     ports.ItemRepository
	log      ports.ReminderLog
	notifier ports.Notifier
	policy   PolicySource
	clock    clock.Clock
	logger   *slog.Logger
}

func NewReminders(repo ports.ItemRepository, log ports.ReminderLog, notifier ports.Notifier,
	policy PolicySource, clk clock.Clock, logger *slog.Logger) *Reminders {
	if logger == nil {
		logger = slog.Default()
	}
	return &Reminders{repo: repo, log: log, notifier: notifier, policy: policy, clock: clk, logger: logger}
}

func (r *Reminders) Tick(ctx context.Context) (int, error) {
	now := r.clock.Now()
	items, err := r.repo.ListActive(ctx)
	if err != nil {
		return 0, fmt.Errorf("list active items: %w", err)
	}
	sent, err := r.log.SentForActive(ctx)
	if err != nil {
		return 0, fmt.Errorf("load reminder log: %w", err)
	}

	var errs []error
	delivered := 0
	policy, err := r.policy.Policy(ctx)
	if err != nil {
		return 0, fmt.Errorf("load reminder policy: %w", err)
	}

	for _, d := range reminder.Evaluate(policy, now, items, sent) {
		if err := r.deliver(ctx, d, now); err != nil {
			errs = append(errs, fmt.Errorf("item %d: %w", d.Item.ID, err))
			continue
		}
		delivered++
	}
	return delivered, errors.Join(errs...)
}

func (r *Reminders) deliver(ctx context.Context, d reminder.Decision, now time.Time) error {
	id := d.Item.ID

	cleanup := func(fn func(ctx context.Context)) {
		// Detached from ctx so a shutdown cannot leave an unsent reminder marked as sent.
		cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		fn(cctx)
	}
	rollbackMarks := func() {
		if len(d.Triggered) == 0 {
			return
		}
		cleanup(func(c context.Context) {
			if err := r.log.Unmark(c, id, d.Triggered); err != nil {
				r.logger.Error("rollback of reminder record failed", "item", id, "error", err)
			}
		})
	}

	if len(d.Triggered) > 0 {
		if err := r.log.MarkSent(ctx, id, d.Triggered, now); err != nil {
			return fmt.Errorf("record reminder: %w", err)
		}
	}
	if d.ClearSnooze {
		if err := r.repo.SetSnooze(ctx, id, time.Time{}, now); err != nil {
			rollbackMarks()
			return fmt.Errorf("clear snooze: %w", err)
		}
	}

	if err := r.notifier.Notify(ctx, d); err != nil {
		rollbackMarks()
		if d.ClearSnooze {
			cleanup(func(c context.Context) {
				if rerr := r.repo.SetSnooze(c, id, d.Item.SnoozedUntil, now); rerr != nil {
					r.logger.Error("snooze restore failed", "item", id, "error", rerr)
				}
			})
		}
		return fmt.Errorf("notify: %w", err)
	}
	r.logger.Info("reminder sent", "item", id, "reason", d.Reason, "offset", d.Offset)
	return nil
}
