-- Initial schema. All timestamps are Unix seconds (UTC); 0 means "not set".

CREATE TABLE items (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    source        TEXT    NOT NULL,
    external_id   TEXT    NOT NULL,
    title         TEXT    NOT NULL,
    course        TEXT    NOT NULL DEFAULT '',
    url           TEXT    NOT NULL DEFAULT '',
    description   TEXT    NOT NULL DEFAULT '',
    due_at        INTEGER NOT NULL,
    status        TEXT    NOT NULL DEFAULT 'open'
                  CHECK (status IN ('open', 'done', 'dismissed', 'removed')),
    snoozed_until INTEGER NOT NULL DEFAULT 0,
    first_seen_at INTEGER NOT NULL,
    updated_at    INTEGER NOT NULL,
    UNIQUE (source, external_id)
);

CREATE INDEX idx_items_status_due ON items (status, due_at);

-- Which reminder offsets were already delivered for an item.
CREATE TABLE reminders_sent (
    item_id        INTEGER NOT NULL REFERENCES items (id) ON DELETE CASCADE,
    offset_seconds INTEGER NOT NULL,
    sent_at        INTEGER NOT NULL,
    PRIMARY KEY (item_id, offset_seconds)
) WITHOUT ROWID;

-- Encrypted user credentials (see internal/secrets).
CREATE TABLE secrets (
    name       TEXT    PRIMARY KEY,
    value      BLOB    NOT NULL,
    updated_at INTEGER NOT NULL
) WITHOUT ROWID;
