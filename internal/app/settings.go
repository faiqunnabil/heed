package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"heed/internal/clock"
	"heed/internal/config"
	"heed/internal/ports"
	"heed/internal/reminder"
)

const (
	KeyOffsets     = "reminder.offsets"
	KeyQuietHours  = "reminder.quiet_hours"
	KeyBriefTime   = "brief.time"
	KeyBriefAlways = "brief.always"
	KeyMention     = "notify.mention"
)

var ErrUnknownSetting = errors.New("unknown setting")

type Settings struct {
	Offsets      []time.Duration
	Quiet        reminder.QuietHours
	UrgentWithin time.Duration
	Location     *time.Location
	BriefEnabled bool
	BriefAt      time.Duration
	BriefAlways  bool
	Mention      bool
	Overridden   map[string]bool
}

func (s Settings) Policy() reminder.Policy {
	return reminder.Policy{
		Offsets:      s.Offsets,
		Quiet:        s.Quiet,
		UrgentWithin: s.UrgentWithin,
		Location:     s.Location,
	}
}

func DefaultSettings(cfg config.Config) Settings {
	return Settings{
		Offsets:      cfg.Reminder.Offsets,
		Quiet:        cfg.Reminder.Quiet,
		UrgentWithin: cfg.Reminder.UrgentWithin,
		Location:     cfg.Timezone,
		BriefEnabled: cfg.Brief.Enabled,
		BriefAt:      cfg.Brief.At,
		Mention:      true,
	}
}

type setting struct {
	normalize func(raw string) (string, error)
	apply     func(s *Settings, value string) error
}

var settingsSpec = map[string]setting{
	KeyOffsets: {
		normalize: func(raw string) (string, error) {
			offsets, err := config.ParseOffsets(raw)
			if err != nil {
				return "", err
			}
			return config.FormatOffsets(offsets), nil
		},
		apply: func(s *Settings, v string) (err error) {
			s.Offsets, err = config.ParseOffsets(v)
			return err
		},
	},
	KeyQuietHours: {
		normalize: func(raw string) (string, error) {
			q, err := config.ParseQuietHours(raw)
			if err != nil {
				return "", err
			}
			return config.FormatQuietHours(q), nil
		},
		apply: func(s *Settings, v string) (err error) {
			s.Quiet, err = config.ParseQuietHours(v)
			return err
		},
	},
	KeyBriefTime: {
		normalize: func(raw string) (string, error) {
			at, on, err := config.ParseBriefTime(raw)
			switch {
			case err != nil:
				return "", err
			case !on:
				return "off", nil
			}
			return config.FormatClock(at), nil
		},
		apply: func(s *Settings, v string) (err error) {
			s.BriefAt, s.BriefEnabled, err = config.ParseBriefTime(v)
			return err
		},
	},
	KeyBriefAlways: boolSetting(func(s *Settings, b bool) { s.BriefAlways = b }),
	KeyMention:     boolSetting(func(s *Settings, b bool) { s.Mention = b }),
}

func boolSetting(set func(*Settings, bool)) setting {
	return setting{
		normalize: func(raw string) (string, error) {
			b, err := parseSwitch(raw)
			if err != nil {
				return "", err
			}
			if b {
				return "on", nil
			}
			return "off", nil
		},
		apply: func(s *Settings, v string) error {
			b, err := parseSwitch(v)
			if err == nil {
				set(s, b)
			}
			return err
		},
	}
}

func parseSwitch(raw string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "on", "true", "ya", "1":
		return true, nil
	case "off", "false", "tidak", "0":
		return false, nil
	}
	return false, fmt.Errorf("invalid switch %q (use on or off)", raw)
}

type SettingsService struct {
	store    ports.SettingsStore
	defaults Settings
	clock    clock.Clock
	log      *slog.Logger
}

func NewSettingsService(store ports.SettingsStore, defaults Settings, clk clock.Clock, log *slog.Logger) *SettingsService {
	if log == nil {
		log = slog.Default()
	}
	return &SettingsService{store: store, defaults: defaults, clock: clk, log: log}
}

func (s *SettingsService) Current(ctx context.Context) (Settings, error) {
	stored, err := s.store.Settings(ctx)
	if err != nil {
		return Settings{}, fmt.Errorf("load settings: %w", err)
	}
	cur := s.defaults
	cur.Overridden = map[string]bool{}
	for key, value := range stored {
		spec, ok := settingsSpec[key]
		if !ok {
			continue
		}
		next := cur
		if err := spec.apply(&next, value); err != nil {
			s.log.Warn("ignoring invalid stored setting", "key", key, "error", err)
			continue
		}
		cur = next
		cur.Overridden[key] = true
	}
	return cur, nil
}

func (s *SettingsService) Policy(ctx context.Context) (reminder.Policy, error) {
	cur, err := s.Current(ctx)
	if err != nil {
		return reminder.Policy{}, err
	}
	return cur.Policy(), nil
}

func (s *SettingsService) Set(ctx context.Context, key, raw string) error {
	spec, ok := settingsSpec[key]
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnknownSetting, key)
	}
	value, err := spec.normalize(raw)
	if err != nil {
		return &InvalidSettingError{Key: key, Err: err}
	}
	return s.store.PutSetting(ctx, key, value, s.clock.Now())
}

func (s *SettingsService) Reset(ctx context.Context) error {
	return s.store.ClearSettings(ctx)
}

type InvalidSettingError struct {
	Key string
	Err error
}

func (e *InvalidSettingError) Error() string { return e.Key + ": " + e.Err.Error() }

func (e *InvalidSettingError) Unwrap() error { return e.Err }

type PolicySource interface {
	Policy(ctx context.Context) (reminder.Policy, error)
}

type StaticPolicy reminder.Policy

func (p StaticPolicy) Policy(context.Context) (reminder.Policy, error) {
	return reminder.Policy(p), nil
}
