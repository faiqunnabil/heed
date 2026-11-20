package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"

	"heed/internal/app"
	"heed/internal/clock"
	"heed/internal/config"
	"heed/internal/domain"
	"heed/internal/ports"
	"heed/internal/secrets"
	"heed/internal/source/brone"
	"heed/internal/store/sqlite"
)

type runtime struct {
	cfg      config.Config
	log      *slog.Logger
	clock    clock.Clock
	db       *sqlite.DB
	vault    *secrets.Vault
	brone    *brone.Source
	health   *app.Health
	tasks    *app.Tasks
	syncer   *app.Syncer
	settings *app.SettingsService
	brief    *app.Brief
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
	box, err := secrets.NewBox(cfg.EncryptionKey)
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
	return rt, nil
}

func (r *runtime) close() { _ = r.db.Close() }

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
			Msg:  fmt.Sprintf("URL kalender Brone belum diatur: jalankan `heed secret set %s`", secrets.NameBroneICalURL),
		}
	default:
		return "", err
	}
}

func loadConfig(mode config.Mode) (config.Config, error) {
	return config.Load(os.Getenv, mode)
}
