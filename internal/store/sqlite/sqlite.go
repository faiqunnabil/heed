package sqlite

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"heed/internal/domain"
	"heed/internal/ports"
	"heed/internal/reminder"
	"heed/internal/secrets"
)

var (
	_ ports.ItemRepository = (*DB)(nil)
	_ ports.ReminderLog    = (*DB)(nil)
	_ ports.SyncLog        = (*DB)(nil)
	_ ports.SettingsStore  = (*DB)(nil)
	_ ports.BriefLog       = (*DB)(nil)
	_ ports.StateStore     = (*DB)(nil)
	_ secrets.Store        = (*DB)(nil)
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

const DriverName = "sqlite"

type DB struct{ db *sql.DB }

func Open(ctx context.Context, path string) (*DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("sqlite: create data dir: %w", err)
	}
	escaped := strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23").Replace(filepath.ToSlash(path))
	dsn := "file:" + escaped +
		"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)"
	sqlDB, err := sql.Open(DriverName, dsn)
	if err != nil {
		return nil, fmt.Errorf("sqlite: open: %w", err)
	}
	// A single connection matches SQLite's single-writer model and avoids SQLITE_BUSY.
	sqlDB.SetMaxOpenConns(1)
	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("sqlite: connect: %w", err)
	}
	_ = os.Chmod(path, 0o600)
	return &DB{db: sqlDB}, nil
}

func (d *DB) Close() error { return d.db.Close() }

func (d *DB) Migrate(ctx context.Context) error {
	if _, err := d.db.ExecContext(ctx,
		`CREATE TABLE IF NOT EXISTS schema_migrations (version TEXT PRIMARY KEY, applied_at INTEGER NOT NULL)`); err != nil {
		return fmt.Errorf("sqlite: schema_migrations: %w", err)
	}
	entries, err := migrationsFS.ReadDir("migrations")
	if err != nil {
		return err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".sql") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	for _, name := range names {
		var applied int
		if err := d.db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM schema_migrations WHERE version = ?`, name).Scan(&applied); err != nil {
			return fmt.Errorf("sqlite: check migration %s: %w", name, err)
		}
		if applied > 0 {
			continue
		}
		body, err := migrationsFS.ReadFile("migrations/" + name)
		if err != nil {
			return err
		}
		if err := d.inTx(ctx, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, string(body)); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx,
				`INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`, name, time.Now().Unix())
			return err
		}); err != nil {
			return fmt.Errorf("sqlite: migration %s: %w", name, err)
		}
	}
	return nil
}

func (d *DB) inTx(ctx context.Context, fn func(*sql.Tx) error) (err error) {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func toUnix(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

func fromUnix(v int64) time.Time {
	if v == 0 {
		return time.Time{}
	}
	return time.Unix(v, 0)
}

const itemColumns = `id, source, external_id, title, course, url, description,
	due_at, status, snoozed_until, first_seen_at, updated_at`

type scanner interface{ Scan(dest ...any) error }

func scanItem(s scanner) (domain.Item, error) {
	var (
		it                                 domain.Item
		source, status                     string
		due, snoozed, firstSeen, updatedAt int64
	)
	if err := s.Scan(&it.ID, &source, &it.ExternalID, &it.Title, &it.Course, &it.URL,
		&it.Description, &due, &status, &snoozed, &firstSeen, &updatedAt); err != nil {
		return domain.Item{}, err
	}
	it.Source, it.Status = domain.Source(source), domain.Status(status)
	it.DueAt, it.SnoozedUntil = fromUnix(due), fromUnix(snoozed)
	it.FirstSeenAt, it.UpdatedAt = fromUnix(firstSeen), fromUnix(updatedAt)
	return it, nil
}

func (d *DB) queryItems(ctx context.Context, query string, args ...any) ([]domain.Item, error) {
	rows, err := d.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Item
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (d *DB) ListBySource(ctx context.Context, src domain.Source) ([]domain.Item, error) {
	return d.queryItems(ctx, `SELECT `+itemColumns+` FROM items WHERE source = ? ORDER BY id`, string(src))
}

func (d *DB) ListActive(ctx context.Context) ([]domain.Item, error) {
	return d.queryItems(ctx, `SELECT `+itemColumns+` FROM items WHERE status = 'open' ORDER BY due_at, id`)
}

func (d *DB) ListUpcoming(ctx context.Context, from, until time.Time, limit int) ([]domain.Item, error) {
	if limit <= 0 {
		limit = -1
	}
	u := toUnix(until)
	return d.queryItems(ctx, `SELECT `+itemColumns+` FROM items
		WHERE status = 'open' AND due_at >= ? AND (? = 0 OR due_at < ?)
		ORDER BY due_at, id LIMIT ?`, toUnix(from), u, u, limit)
}

func (d *DB) Get(ctx context.Context, id int64) (domain.Item, error) {
	it, err := scanItem(d.db.QueryRowContext(ctx, `SELECT `+itemColumns+` FROM items WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Item{}, domain.ErrNotFound
	}
	return it, err
}

func (d *DB) Apply(ctx context.Context, cs ports.ChangeSet) error {
	at := toUnix(cs.At)
	return d.inTx(ctx, func(tx *sql.Tx) error {
		for _, it := range cs.Insert {
			status := it.Status
			if status == "" {
				status = domain.StatusOpen
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO items
				(source, external_id, title, course, url, description, due_at, status, snoozed_until, first_seen_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?)`,
				string(it.Source), it.ExternalID, it.Title, it.Course, it.URL, it.Description,
				toUnix(it.DueAt), string(status), at, at); err != nil {
				return fmt.Errorf("insert %s/%s: %w", it.Source, it.ExternalID, err)
			}
		}
		for _, it := range cs.Update {
			if err := mustAffect(tx.ExecContext(ctx, `UPDATE items
				SET title = ?, course = ?, url = ?, description = ?, due_at = ?, updated_at = ?
				WHERE id = ?`,
				it.Title, it.Course, it.URL, it.Description, toUnix(it.DueAt), at, it.ID)); err != nil {
				return fmt.Errorf("update item %d: %w", it.ID, err)
			}
		}
		for _, sc := range cs.SetStatus {
			if !sc.Status.Valid() {
				return fmt.Errorf("invalid status %q", sc.Status)
			}
			if err := mustAffect(tx.ExecContext(ctx,
				`UPDATE items SET status = ?, updated_at = ? WHERE id = ?`, string(sc.Status), at, sc.ID)); err != nil {
				return fmt.Errorf("set status of item %d: %w", sc.ID, err)
			}
		}
		for _, id := range cs.ResetReminders {
			if _, err := tx.ExecContext(ctx, `DELETE FROM reminders_sent WHERE item_id = ?`, id); err != nil {
				return fmt.Errorf("reset reminders of item %d: %w", id, err)
			}
			if _, err := tx.ExecContext(ctx, `UPDATE items SET snoozed_until = 0 WHERE id = ?`, id); err != nil {
				return fmt.Errorf("clear snooze of item %d: %w", id, err)
			}
		}
		return nil
	})
}

func (d *DB) SetStatus(ctx context.Context, id int64, st domain.Status, at time.Time) error {
	if !st.Valid() {
		return fmt.Errorf("sqlite: invalid status %q", st)
	}
	return mustAffect(d.db.ExecContext(ctx,
		`UPDATE items SET status = ?, updated_at = ? WHERE id = ?`, string(st), toUnix(at), id))
}

func (d *DB) SetSnooze(ctx context.Context, id int64, until, at time.Time) error {
	return mustAffect(d.db.ExecContext(ctx,
		`UPDATE items SET snoozed_until = ?, updated_at = ? WHERE id = ?`, toUnix(until), toUnix(at), id))
}

func mustAffect(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (d *DB) SentForActive(ctx context.Context) (reminder.Sent, error) {
	rows, err := d.db.QueryContext(ctx, `SELECT r.item_id, r.offset_seconds
		FROM reminders_sent r JOIN items i ON i.id = r.item_id WHERE i.status = 'open'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := reminder.Sent{}
	for rows.Next() {
		var id, secs int64
		if err := rows.Scan(&id, &secs); err != nil {
			return nil, err
		}
		if out[id] == nil {
			out[id] = map[time.Duration]struct{}{}
		}
		out[id][time.Duration(secs)*time.Second] = struct{}{}
	}
	return out, rows.Err()
}

func (d *DB) MarkSent(ctx context.Context, itemID int64, offsets []time.Duration, at time.Time) error {
	return d.inTx(ctx, func(tx *sql.Tx) error {
		for _, off := range offsets {
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO reminders_sent
				(item_id, offset_seconds, sent_at) VALUES (?, ?, ?)`,
				itemID, int64(off/time.Second), toUnix(at)); err != nil {
				return err
			}
		}
		return nil
	})
}

func (d *DB) Unmark(ctx context.Context, itemID int64, offsets []time.Duration) error {
	return d.inTx(ctx, func(tx *sql.Tx) error {
		for _, off := range offsets {
			if _, err := tx.ExecContext(ctx,
				`DELETE FROM reminders_sent WHERE item_id = ? AND offset_seconds = ?`,
				itemID, int64(off/time.Second)); err != nil {
				return err
			}
		}
		return nil
	})
}

func (d *DB) GetSecret(ctx context.Context, name string) ([]byte, error) {
	var blob []byte
	err := d.db.QueryRowContext(ctx, `SELECT value FROM secrets WHERE name = ?`, name).Scan(&blob)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return blob, err
}

func (d *DB) PutSecret(ctx context.Context, name string, blob []byte, at time.Time) error {
	_, err := d.db.ExecContext(ctx, `INSERT INTO secrets (name, value, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(name) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		name, blob, toUnix(at))
	return err
}

func (d *DB) DeleteSecret(ctx context.Context, name string) error {
	_, err := d.db.ExecContext(ctx, `DELETE FROM secrets WHERE name = ?`, name)
	return err
}

func (d *DB) ListSecrets(ctx context.Context) ([]string, error) {
	rows, err := d.db.QueryContext(ctx, `SELECT name FROM secrets ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

const syncRunsKept = 1000

const syncRunColumns = `source, started_at, duration_ms, ok, error,
	fetched, added, updated, reopened, removed, ignored`

func (d *DB) RecordSyncRun(ctx context.Context, r ports.SyncRun) error {
	return d.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO sync_runs (`+syncRunColumns+`)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			string(r.Source), toUnix(r.At), r.Duration.Milliseconds(), r.OK, r.Error,
			r.Fetched, r.Added, r.Updated, r.Reopened, r.Removed, r.Ignored); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM sync_runs WHERE source = ? AND id NOT IN
			(SELECT id FROM sync_runs WHERE source = ? ORDER BY id DESC LIMIT ?)`,
			string(r.Source), string(r.Source), syncRunsKept)
		return err
	})
}

func (d *DB) RecentSyncRuns(ctx context.Context, src domain.Source, limit int) ([]ports.SyncRun, error) {
	rows, err := d.db.QueryContext(ctx, `SELECT `+syncRunColumns+` FROM sync_runs
		WHERE source = ? ORDER BY id DESC LIMIT ?`, string(src), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ports.SyncRun
	for rows.Next() {
		r, err := scanSyncRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (d *DB) LastSuccessfulSyncRun(ctx context.Context, src domain.Source) (ports.SyncRun, error) {
	r, err := scanSyncRun(d.db.QueryRowContext(ctx, `SELECT `+syncRunColumns+` FROM sync_runs
		WHERE source = ? AND ok = 1 ORDER BY id DESC LIMIT 1`, string(src)))
	if errors.Is(err, sql.ErrNoRows) {
		return ports.SyncRun{}, domain.ErrNotFound
	}
	return r, err
}

type rowScanner interface{ Scan(dest ...any) error }

func scanSyncRun(s rowScanner) (ports.SyncRun, error) {
	var (
		r        ports.SyncRun
		src      string
		started  int64
		duration int64
	)
	if err := s.Scan(&src, &started, &duration, &r.OK, &r.Error,
		&r.Fetched, &r.Added, &r.Updated, &r.Reopened, &r.Removed, &r.Ignored); err != nil {
		return ports.SyncRun{}, err
	}
	r.Source = domain.Source(src)
	r.At = fromUnix(started)
	r.Duration = time.Duration(duration) * time.Millisecond
	return r, nil
}

func (d *DB) Settings(ctx context.Context) (map[string]string, error) {
	rows, err := d.db.QueryContext(ctx, `SELECT key, value FROM settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

func (d *DB) PutSetting(ctx context.Context, key, value string, at time.Time) error {
	_, err := d.db.ExecContext(ctx, `INSERT INTO settings (key, value, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		key, value, toUnix(at))
	return err
}

func (d *DB) ClearSettings(ctx context.Context) error {
	_, err := d.db.ExecContext(ctx, `DELETE FROM settings`)
	return err
}

func (d *DB) ClaimBrief(ctx context.Context, day string, at time.Time) (bool, error) {
	res, err := d.db.ExecContext(ctx, `INSERT OR IGNORE INTO brief_log (day, sent_at) VALUES (?, ?)`, day, toUnix(at))
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func (d *DB) ReleaseBrief(ctx context.Context, day string) error {
	_, err := d.db.ExecContext(ctx, `DELETE FROM brief_log WHERE day = ?`, day)
	return err
}

func (d *DB) State(ctx context.Context, key string) (string, error) {
	var v string
	err := d.db.QueryRowContext(ctx, `SELECT value FROM instance_state WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", domain.ErrNotFound
	}
	return v, err
}

func (d *DB) PutState(ctx context.Context, key, value string, at time.Time) error {
	_, err := d.db.ExecContext(ctx, `INSERT INTO instance_state (key, value, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		key, value, toUnix(at))
	return err
}
