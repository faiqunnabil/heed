package ports

import (
	"context"
	"errors"
	"time"

	"heed/internal/domain"
	"heed/internal/reminder"
)

type Source interface {
	Name() domain.Source
	Fetch(ctx context.Context) ([]domain.Item, error)
}

type StatusChange struct {
	ID     int64
	Status domain.Status
}

type ChangeSet struct {
	At             time.Time
	Insert         []domain.Item
	Update         []domain.Item
	SetStatus      []StatusChange
	ResetReminders []int64
}

func (c ChangeSet) Empty() bool {
	return len(c.Insert) == 0 && len(c.Update) == 0 &&
		len(c.SetStatus) == 0 && len(c.ResetReminders) == 0
}

type ItemRepository interface {
	ListBySource(ctx context.Context, src domain.Source) ([]domain.Item, error)
	ListActive(ctx context.Context) ([]domain.Item, error)
	ListUpcoming(ctx context.Context, from, until time.Time, limit int) ([]domain.Item, error)
	Get(ctx context.Context, id int64) (domain.Item, error)
	Apply(ctx context.Context, cs ChangeSet) error
	SetStatus(ctx context.Context, id int64, st domain.Status, at time.Time) error
	SetSnooze(ctx context.Context, id int64, until, at time.Time) error
}

type ReminderLog interface {
	SentForActive(ctx context.Context) (reminder.Sent, error)
	MarkSent(ctx context.Context, itemID int64, offsets []time.Duration, at time.Time) error
	Unmark(ctx context.Context, itemID int64, offsets []time.Duration) error
}

type Notifier interface {
	Notify(ctx context.Context, d reminder.Decision) error
}

var (
	ErrSourceNotConfigured = errors.New("source not configured")
	ErrSourceAuth          = errors.New("source rejected the credentials")
	ErrSourceUnavailable   = errors.New("source unavailable")
)

type SourceError struct {
	Kind error
	Msg  string
	Err  error
}

func (e *SourceError) Error() string {
	if e.Err != nil {
		return e.Msg + ": " + e.Err.Error()
	}
	return e.Msg
}

func (e *SourceError) Unwrap() []error { return []error{e.Kind, e.Err} }

type SyncRun struct {
	Source   domain.Source
	At       time.Time
	Duration time.Duration
	OK       bool
	Error    string
	Fetched  int
	Added    int
	Updated  int
	Reopened int
	Removed  int
	Ignored  int
}

type SyncLog interface {
	RecordSyncRun(ctx context.Context, run SyncRun) error
	RecentSyncRuns(ctx context.Context, src domain.Source, limit int) ([]SyncRun, error)
	LastSuccessfulSyncRun(ctx context.Context, src domain.Source) (SyncRun, error)
}

type Alerter interface {
	SyncFailing(ctx context.Context, src domain.Source, failures int, cause error) error
	SyncRecovered(ctx context.Context, src domain.Source, failures int) error
}

type SettingsStore interface {
	Settings(ctx context.Context) (map[string]string, error)
	PutSetting(ctx context.Context, key, value string, at time.Time) error
	ClearSettings(ctx context.Context) error
}

type BriefLog interface {
	ClaimBrief(ctx context.Context, day string, at time.Time) (bool, error)
	ReleaseBrief(ctx context.Context, day string) error
}

type StateStore interface {
	State(ctx context.Context, key string) (string, error)
	PutState(ctx context.Context, key, value string, at time.Time) error
}

type SubmissionChecker interface {
	Submitted(ctx context.Context, externalIDs []string) (map[string]bool, error)
}

type CourseDirectory interface {
	CourseNames(ctx context.Context) (map[string]string, error)
}
