package app

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"heed/internal/clock"
	"heed/internal/domain"
	"heed/internal/ports"
)

const (
	briefHorizonDays = 3
	briefLateWindow  = 3 * time.Hour
)

type BriefContent struct {
	Day      time.Time
	Today    []domain.Item
	Upcoming []domain.Item
	Overdue  int
}

func (c BriefContent) Empty() bool {
	return len(c.Today) == 0 && len(c.Upcoming) == 0 && c.Overdue == 0
}

type BriefSender interface {
	SendBrief(ctx context.Context, c BriefContent) error
}

type Brief struct {
	repo     ports.ItemRepository
	log      ports.BriefLog
	sender   BriefSender
	settings *SettingsService
	clock    clock.Clock
	logger   *slog.Logger
}

func NewBrief(repo ports.ItemRepository, log ports.BriefLog, settings *SettingsService,
	clk clock.Clock, logger *slog.Logger) *Brief {
	if logger == nil {
		logger = slog.Default()
	}
	return &Brief{repo: repo, log: log, settings: settings, clock: clk, logger: logger}
}

func (b *Brief) SetSender(s BriefSender) { b.sender = s }

func (b *Brief) Compose(ctx context.Context, now time.Time, loc *time.Location) (BriefContent, error) {
	items, err := b.repo.ListActive(ctx)
	if err != nil {
		return BriefContent{}, fmt.Errorf("list active items: %w", err)
	}
	day := startOfDay(now, loc)
	endToday := day.AddDate(0, 0, 1)
	horizon := day.AddDate(0, 0, 1+briefHorizonDays)

	c := BriefContent{Day: day}
	for _, it := range items {
		switch {
		case it.DueAt.Before(now):
			c.Overdue++
		case it.DueAt.Before(endToday):
			c.Today = append(c.Today, it)
		case it.DueAt.Before(horizon):
			c.Upcoming = append(c.Upcoming, it)
		}
	}
	return c, nil
}

func (b *Brief) Tick(ctx context.Context) (bool, error) {
	st, err := b.settings.Current(ctx)
	if err != nil {
		return false, err
	}
	now := b.clock.Now()
	if b.sender == nil || !st.BriefEnabled || !briefDue(st, now) {
		return false, nil
	}

	day := startOfDay(now, st.Location).Format(time.DateOnly)
	claimed, err := b.log.ClaimBrief(ctx, day, now)
	if err != nil || !claimed {
		return false, err
	}

	content, err := b.Compose(ctx, now, st.Location)
	if err == nil && content.Empty() && !st.BriefAlways {
		b.logger.Info("brief skipped: nothing to report", "day", day)
		return false, nil
	}
	if err == nil {
		err = b.sender.SendBrief(ctx, content)
	}
	if err != nil {
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if rerr := b.log.ReleaseBrief(rctx, day); rerr != nil {
			b.logger.Error("releasing brief claim failed", "day", day, "error", rerr)
		}
		return false, fmt.Errorf("send brief: %w", err)
	}
	b.logger.Info("brief sent", "day", day)
	return true, nil
}

func briefDue(st Settings, now time.Time) bool {
	day := startOfDay(now, st.Location)
	start := day.Add(st.BriefAt)
	if st.Quiet.Contains(start, st.Location) {
		if end := day.Add(st.Quiet.End); end.After(start) {
			start = end
		}
	}
	return !now.Before(start) && now.Before(start.Add(briefLateWindow)) && !st.Quiet.Contains(now, st.Location)
}

func startOfDay(t time.Time, loc *time.Location) time.Time {
	if loc == nil {
		loc = time.UTC
	}
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, loc)
}
