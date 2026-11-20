package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"

	"ubot/internal/app"
	"ubot/internal/clock"
	"ubot/internal/config"
	"ubot/internal/domain"
	"ubot/internal/secrets"
	"ubot/internal/source/brone"
	"ubot/internal/store/sqlite"
)

// runtime is the composition root: it builds every long-lived object once and
// wires the dependencies. Nothing else in the program constructs adapters.
type runtime struct {
	cfg    config.Config
	log    *slog.Logger
	clock  clock.Clock
	db     *sqlite.DB
	vault  *secrets.Vault
	brone  *brone.Source
	health *app.Health
	tasks  *app.Tasks
	syncer *app.Syncer
}

func newRuntime(ctx context.Context, cfg config.Config, log *slog.Logger) (*runtime, error) {
	db, err := sqlite.Open(cfg.DBPath())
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
	rt.brone = brone.New(rt.broneURL, cfg.Timezone, brone.WithUserAgent("ubot/"+version))
	rt.health = app.NewHealth(clk.Now())
	rt.tasks = app.NewTasks(db, clk)
	rt.syncer = app.NewSyncer(rt.brone, db, clk, rt.health, log)
	return rt, nil
}

func (r *runtime) close() { _ = r.db.Close() }

// broneURL returns the calendar export URL: the encrypted secret first, then
// the UBOT_BRONE_ICAL_URL environment variable as a fallback.
func (r *runtime) broneURL(ctx context.Context) (string, error) {
	v, err := r.vault.Get(ctx, secrets.NameBroneICalURL)
	switch {
	case err == nil:
		return v, nil
	case errors.Is(err, domain.ErrNotFound):
		if r.cfg.BroneICalURL != "" {
			return r.cfg.BroneICalURL, nil
		}
		return "", fmt.Errorf("URL kalender Brone belum diatur: jalankan `ubot secret set %s`", secrets.NameBroneICalURL)
	default:
		return "", err
	}
}

// loadConfig reads configuration from the environment.
func loadConfig(mode config.Mode) (config.Config, error) {
	return config.Load(os.Getenv, mode)
}
