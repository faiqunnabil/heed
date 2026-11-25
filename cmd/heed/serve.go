package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"heed/internal/adapters/discord"
	"heed/internal/app"
	"heed/internal/config"
	"heed/internal/present"
	"heed/internal/scheduler"
)

func cmdServe(stderr io.Writer) error {
	cfg, err := loadConfig(config.ModeServe)
	if err != nil {
		return fmt.Errorf("invalid configuration:\n%w", err)
	}
	log := cfg.Log.NewLogger(stderr)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	rt, err := newRuntime(ctx, cfg, log)
	if err != nil {
		return err
	}
	defer rt.close()

	setupCode, err := app.NewSetupCode()
	if err != nil {
		return err
	}
	bot, err := discord.New(discord.Config{
		Token:   cfg.Discord.Token,
		GuildID: cfg.Discord.GuildID,
	}, discord.Deps{
		Tasks:       rt.tasks,
		Health:      rt.health,
		Syncer:      rt.syncer,
		Settings:    rt.settings,
		Brief:       rt.brief,
		Binding:     rt.binding,
		Connector:   rt.connector,
		Submissions: rt.submissions,
		SetupCode:   setupCode,
		Clock:       rt.clock,
		Location:    cfg.Timezone,
		Version:     version,
		Logger:      log,
	})
	if err != nil {
		return err
	}
	if err := bot.Start(ctx); err != nil {
		return err
	}
	defer func() { _ = bot.Close() }()
	rt.syncer.SetAlerter(bot, cfg.NotifyAfter)
	rt.syncer.SetChangeNotifier(bot)
	rt.brief.SetSender(bot)

	reminders := app.NewReminders(rt.db, rt.db, bot, rt.settings, rt.clock, log)

	var wg sync.WaitGroup
	run := func(every func(context.Context)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			every(ctx)
		}()
	}
	run(func(ctx context.Context) {
		scheduler.Every(ctx, "sync", cfg.SyncInterval, scheduler.Options{Immediately: true, Jitter: 0.1},
			func(ctx context.Context) error { _, err := rt.syncer.Run(ctx); return err }, log)
	})
	run(func(ctx context.Context) {
		scheduler.Every(ctx, "reminders", cfg.Reminder.TickInterval, scheduler.Options{Immediately: true},
			func(ctx context.Context) error {
				if !rt.binding.Current().Bound() {
					return nil
				}
				_, err := reminders.Tick(ctx)
				return err
			}, log)
	})
	run(func(ctx context.Context) {
		scheduler.Every(ctx, "brief", time.Minute, scheduler.Options{Immediately: true},
			func(ctx context.Context) error {
				if !rt.binding.Current().Bound() {
					return nil
				}
				_, err := rt.brief.Tick(ctx)
				return err
			}, log)
	})

	log.Info("heed started",
		"version", version,
		"timezone", cfg.Timezone.String(),
		"sync_interval", cfg.SyncInterval.String(),
		"offsets", fmt.Sprint(cfg.Reminder.Offsets))
	if !rt.binding.Current().Bound() {
		fmt.Fprint(stderr, present.SetupBanner(bot.InviteURL(), setupCode))
	}

	<-ctx.Done()
	log.Info("shutting down")
	wg.Wait()
	return nil
}
