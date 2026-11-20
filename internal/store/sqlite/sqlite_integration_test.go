//go:build integration

// These tests need the real SQLite driver, so they are opt-in:
//
//	go test -tags integration ./internal/store/sqlite/
package sqlite_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"heed/internal/clock"
	"heed/internal/domain"
	"heed/internal/ports"
	"heed/internal/secrets"
	"heed/internal/store/sqlite"
)

func open(t *testing.T) *sqlite.DB {
	t.Helper()
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "sub", "heed.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestMigrateIsIdempotent(t *testing.T) {
	db := open(t)
	if err := db.Migrate(context.Background()); err != nil {
		t.Fatalf("second Migrate: %v", err)
	}
}

func TestItemLifecycle(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	now := time.Unix(1_800_000_000, 0)

	err := db.Apply(ctx, ports.ChangeSet{At: now, Insert: []domain.Item{
		{Source: domain.SourceBrone, ExternalID: "a", Title: "A", Course: "MK", DueAt: now.Add(time.Hour)},
		{Source: domain.SourceBrone, ExternalID: "b", Title: "B", DueAt: now.Add(48 * time.Hour)},
	}})
	if err != nil {
		t.Fatal(err)
	}
	// Inserting the same (source, external_id) again must fail and change nothing.
	if err := db.Apply(ctx, ports.ChangeSet{At: now, Insert: []domain.Item{
		{Source: domain.SourceBrone, ExternalID: "c", Title: "C", DueAt: now.Add(time.Hour)},
		{Source: domain.SourceBrone, ExternalID: "a", Title: "dup", DueAt: now.Add(time.Hour)},
	}}); err == nil {
		t.Fatal("expected a uniqueness error")
	}
	all, err := db.ListBySource(ctx, domain.SourceBrone)
	if err != nil || len(all) != 2 {
		t.Fatalf("Apply must be atomic: %d items, err=%v", len(all), err)
	}

	up, err := db.ListUpcoming(ctx, now, now.Add(24*time.Hour), 10)
	if err != nil || len(up) != 1 || up[0].ExternalID != "a" {
		t.Fatalf("bounded upcoming = %+v err=%v", up, err)
	}
	if up, _ := db.ListUpcoming(ctx, now, time.Time{}, 1); len(up) != 1 {
		t.Fatal("limit not honoured")
	}

	a := all[0]
	if err := db.SetSnooze(ctx, a.ID, now.Add(30*time.Minute), now); err != nil {
		t.Fatal(err)
	}
	got, _ := db.Get(ctx, a.ID)
	if !got.SnoozedUntil.Equal(now.Add(30 * time.Minute)) {
		t.Errorf("SnoozedUntil = %v", got.SnoozedUntil)
	}
	if err := db.SetStatus(ctx, a.ID, domain.StatusDone, now); err != nil {
		t.Fatal(err)
	}
	if active, _ := db.ListActive(ctx); len(active) != 1 {
		t.Fatalf("active = %d, want 1", len(active))
	}
	if _, err := db.Get(ctx, 9999); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("Get unknown = %v", err)
	}
	if err := db.SetStatus(ctx, 9999, domain.StatusDone, now); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("SetStatus unknown = %v", err)
	}
}

func TestReminderLog(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	now := time.Unix(1_800_000_000, 0)
	if err := db.Apply(ctx, ports.ChangeSet{At: now, Insert: []domain.Item{
		{Source: domain.SourceBrone, ExternalID: "a", Title: "A", DueAt: now.Add(time.Hour)},
	}}); err != nil {
		t.Fatal(err)
	}
	items, _ := db.ListActive(ctx)
	id := items[0].ID

	offsets := []time.Duration{24 * time.Hour, 3 * time.Hour}
	for i := 0; i < 2; i++ { // idempotent
		if err := db.MarkSent(ctx, id, offsets, now); err != nil {
			t.Fatal(err)
		}
	}
	sent, err := db.SentForActive(ctx)
	if err != nil || !sent.Has(id, 3*time.Hour) || !sent.Has(id, 24*time.Hour) {
		t.Fatalf("sent = %v err=%v", sent, err)
	}
	if err := db.Unmark(ctx, id, []time.Duration{3 * time.Hour}); err != nil {
		t.Fatal(err)
	}
	if sent, _ := db.SentForActive(ctx); sent.Has(id, 3*time.Hour) {
		t.Fatal("Unmark did not remove the offset")
	}
	if err := db.Apply(ctx, ports.ChangeSet{At: now, ResetReminders: []int64{id}}); err != nil {
		t.Fatal(err)
	}
	if sent, _ := db.SentForActive(ctx); len(sent[id]) != 0 {
		t.Fatal("ResetReminders did not clear the log")
	}
}

func TestSecretsThroughVault(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	box, err := secrets.NewBox(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	v := secrets.NewVault(box, db, clock.Real{})

	if _, err := v.Get(ctx, "brone_ical_url"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("Get = %v", err)
	}
	for _, val := range []string{"one", "two"} { // second Set overwrites
		if err := v.Set(ctx, "brone_ical_url", val); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := v.Get(ctx, "brone_ical_url"); err != nil || got != "two" {
		t.Fatalf("Get = %q %v", got, err)
	}
	if names, _ := v.Names(ctx); len(names) != 1 {
		t.Fatalf("Names = %v", names)
	}
	if err := v.Delete(ctx, "brone_ical_url"); err != nil {
		t.Fatal(err)
	}
}
