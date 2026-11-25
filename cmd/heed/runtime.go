package main

import (
	"context"
	"errors"
	"log/slog"
	"os"

	"heed/internal/app"
	"heed/internal/clock"
	"heed/internal/config"
	"heed/internal/domain"
	"heed/internal/ports"
	"heed/internal/secrets"
	"heed/internal/source/brone"
	"heed/internal/source/moodle"
	"heed/internal/store/sqlite"
)

type runtime struct {
	cfg         config.Config
	log         *slog.Logger
	clock       clock.Clock
	db          *sqlite.DB
	vault       *secrets.Vault
	brone       *brone.Source
	health      *app.Health
	tasks       *app.Tasks
	syncer      *app.Syncer
	settings    *app.SettingsService
	brief       *app.Brief
	binding     *app.BindingService
	connector   *app.Connector
	submissions *app.SubmissionLinker
}

func newRuntime(ctx context.Context, cfg config.Config, log *slog.Logger) (*runtime, error) {
	db, err := sqlite.Open(ctx, cfg.DBPath())
	if err != nil {
		return nil, err
	}
	if err := db.Migrate(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	key := cfg.EncryptionKey
	if key == nil {
		var created bool
		if key, created, err = secrets.LoadOrCreateKeyFile(cfg.KeyFile); err != nil {
			_ = db.Close()
			return nil, err
		}
		if created {
			log.Warn("generated a new encryption key; back it up separately from the database", "path", cfg.KeyFile)
		}
	}
	box, err := secrets.NewBox(key)
	if err != nil {
		_ = db.Close()
		return nil, err
	}

	clk := clock.Real{}
	rt := &runtime{cfg: cfg, log: log, clock: clk, db: db}
	rt.vault = secrets.NewVault(box, db, clk)
	rt.brone = brone.New(rt.broneURL, cfg.Timezone, brone.WithUserAgent("heed/"+version))
	rt.health = app.NewHealth(clk.Now(), db, domain.SourceBrone)
	rt.tasks = app.NewTasks(db, clk)
	rt.syncer = app.NewSyncer(rt.brone, db, db, clk, log)
	rt.settings = app.NewSettingsService(db, app.DefaultSettings(cfg), clk, log)
	rt.brief = app.NewBrief(db, db, rt.settings, clk, log)
	rt.binding = app.NewBindingService(db, app.Binding{ChannelID: cfg.Discord.ChannelID, OwnerID: cfg.Discord.OwnerID}, clk)
	if _, err := rt.binding.Load(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	rt.connector = app.NewConnector(secrets.NameBroneICalURL, rt.testBroneURL, rt.vault, rt.syncer)
	mdl := moodle.New(cfg.BroneBaseURL, rt.broneToken, moodle.WithUserAgent("heed/"+version), moodle.WithLogger(log))
	rt.syncer.SetSubmissionChecker(mdl)
	rt.syncer.SetCourseDirectory(mdl)
	rt.submissions = app.NewSubmissionLinker(secrets.NameBroneWSToken, mdl, rt.vault, rt.syncer)
	return rt, nil
}

func (r *runtime) close() { _ = r.db.Close() }

func (r *runtime) testBroneURL(ctx context.Context, url string) error {
	src := brone.New(func(context.Context) (string, error) { return url, nil }, r.cfg.Timezone, brone.WithUserAgent("heed/"+version))
	_, err := src.Fetch(ctx)
	return err
}

func (r *runtime) broneToken(ctx context.Context) (string, error) {
	v, err := r.vault.Get(ctx, secrets.NameBroneWSToken)
	if errors.Is(err, domain.ErrNotFound) {
		return "", &ports.SourceError{Kind: ports.ErrSourceNotConfigured, Msg: "submission tracking is not connected"}
	}
	return v, err
}

func (r *runtime) broneURL(ctx context.Context) (string, error) {
	v, err := r.vault.Get(ctx, secrets.NameBroneICalURL)
	switch {
	case err == nil:
		return v, nil
	case errors.Is(err, domain.ErrNotFound):
		if r.cfg.BroneICalURL != "" {
			return r.cfg.BroneICalURL, nil
		}
		return "", &ports.SourceError{
			Kind: ports.ErrSourceNotConfigured,
			Msg:  "the Brone calendar URL is not set: run /connect brone in Discord",
		}
	default:
		return "", err
	}
}

func loadConfig(mode config.Mode) (config.Config, error) {
	return config.Load(os.Getenv, mode)
}
