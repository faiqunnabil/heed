package memory

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"heed/internal/domain"
	"heed/internal/ports"
	"heed/internal/reminder"
	"heed/internal/secrets"
)

var (
	_ ports.ItemRepository = (*Store)(nil)
	_ ports.ReminderLog    = (*Store)(nil)
	_ ports.SyncLog        = (*Store)(nil)
	_ ports.SettingsStore  = (*Store)(nil)
	_ ports.BriefLog       = (*Store)(nil)
	_ ports.StateStore     = (*Store)(nil)
	_ secrets.Store        = (*Store)(nil)
)

type Store struct {
	mu       sync.Mutex
	nextID   int64
	items    map[int64]domain.Item
	sent     map[int64]map[time.Duration]time.Time
	secrets  map[string][]byte
	runs     []ports.SyncRun
	settings map[string]string
	briefs   map[string]time.Time
	state    map[string]string
}

func New() *Store {
	return &Store{
		nextID:   1,
		items:    map[int64]domain.Item{},
		sent:     map[int64]map[time.Duration]time.Time{},
		secrets:  map[string][]byte{},
		settings: map[string]string{},
		briefs:   map[string]time.Time{},
		state:    map[string]string{},
	}
}

func (s *Store) collect(keep func(domain.Item) bool, less func(a, b domain.Item) bool) []domain.Item {
	var out []domain.Item
	for _, it := range s.items {
		if keep(it) {
			out = append(out, it)
		}
	}
	sort.Slice(out, func(i, j int) bool { return less(out[i], out[j]) })
	return out
}

func byID(a, b domain.Item) bool { return a.ID < b.ID }

func byDue(a, b domain.Item) bool {
	if !a.DueAt.Equal(b.DueAt) {
		return a.DueAt.Before(b.DueAt)
	}
	return a.ID < b.ID
}

func (s *Store) ListBySource(ctx context.Context, src domain.Source) ([]domain.Item, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.collect(func(it domain.Item) bool { return it.Source == src }, byID), nil
}

func (s *Store) ListActive(ctx context.Context) ([]domain.Item, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.collect(func(it domain.Item) bool { return it.Active() }, byDue), nil
}

func (s *Store) ListUpcoming(ctx context.Context, from, until time.Time, limit int) ([]domain.Item, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.collect(func(it domain.Item) bool {
		return it.Active() && !it.DueAt.Before(from) && (until.IsZero() || it.DueAt.Before(until))
	}, byDue)
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (s *Store) Get(ctx context.Context, id int64) (domain.Item, error) {
	if err := ctx.Err(); err != nil {
		return domain.Item{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	it, ok := s.items[id]
	if !ok {
		return domain.Item{}, domain.ErrNotFound
	}
	return it, nil
}

func (s *Store) Apply(ctx context.Context, cs ports.ChangeSet) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	taken := map[string]bool{}
	for _, it := range s.items {
		taken[string(it.Source)+"\x00"+it.ExternalID] = true
	}
	for _, it := range cs.Insert {
		key := string(it.Source) + "\x00" + it.ExternalID
		if taken[key] {
			return fmt.Errorf("memory: duplicate item %s/%s", it.Source, it.ExternalID)
		}
		taken[key] = true
	}
	for _, it := range cs.Update {
		if _, ok := s.items[it.ID]; !ok {
			return fmt.Errorf("memory: update unknown item %d: %w", it.ID, domain.ErrNotFound)
		}
	}
	for _, sc := range cs.SetStatus {
		if _, ok := s.items[sc.ID]; !ok {
			return fmt.Errorf("memory: set status of unknown item %d: %w", sc.ID, domain.ErrNotFound)
		}
		if !sc.Status.Valid() {
			return fmt.Errorf("memory: invalid status %q", sc.Status)
		}
	}

	for _, it := range cs.Insert {
		it.ID = s.nextID
		s.nextID++
		if it.Status == "" {
			it.Status = domain.StatusOpen
		}
		it.FirstSeenAt, it.UpdatedAt = cs.At, cs.At
		s.items[it.ID] = it
	}
	for _, u := range cs.Update {
		it := s.items[u.ID]
		it.Title, it.Course, it.URL, it.Description, it.DueAt = u.Title, u.Course, u.URL, u.Description, u.DueAt
		it.UpdatedAt = cs.At
		s.items[it.ID] = it
	}
	for _, sc := range cs.SetStatus {
		it := s.items[sc.ID]
		it.Status, it.UpdatedAt = sc.Status, cs.At
		s.items[it.ID] = it
	}
	for _, id := range cs.ResetReminders {
		delete(s.sent, id)
		if it, ok := s.items[id]; ok {
			it.SnoozedUntil = time.Time{}
			s.items[id] = it
		}
	}
	return nil
}

func (s *Store) SetStatus(ctx context.Context, id int64, st domain.Status, at time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	it, ok := s.items[id]
	if !ok {
		return domain.ErrNotFound
	}
	if !st.Valid() {
		return fmt.Errorf("memory: invalid status %q", st)
	}
	it.Status, it.UpdatedAt = st, at
	s.items[id] = it
	return nil
}

func (s *Store) SetSnooze(ctx context.Context, id int64, until, at time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	it, ok := s.items[id]
	if !ok {
		return domain.ErrNotFound
	}
	it.SnoozedUntil, it.UpdatedAt = until, at
	s.items[id] = it
	return nil
}

func (s *Store) SentForActive(ctx context.Context) (reminder.Sent, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := reminder.Sent{}
	for id, offsets := range s.sent {
		if it, ok := s.items[id]; !ok || !it.Active() {
			continue
		}
		out[id] = map[time.Duration]struct{}{}
		for off := range offsets {
			out[id][off] = struct{}{}
		}
	}
	return out, nil
}

func (s *Store) MarkSent(ctx context.Context, itemID int64, offsets []time.Duration, at time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.items[itemID]; !ok {
		return domain.ErrNotFound
	}
	if s.sent[itemID] == nil {
		s.sent[itemID] = map[time.Duration]time.Time{}
	}
	for _, off := range offsets {
		if _, exists := s.sent[itemID][off]; !exists {
			s.sent[itemID][off] = at
		}
	}
	return nil
}

func (s *Store) Unmark(ctx context.Context, itemID int64, offsets []time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, off := range offsets {
		delete(s.sent[itemID], off)
	}
	return nil
}

func (s *Store) GetSecret(ctx context.Context, name string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.secrets[name]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return append([]byte(nil), b...), nil
}

func (s *Store) PutSecret(ctx context.Context, name string, blob []byte, _ time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.secrets[name] = append([]byte(nil), blob...)
	return nil
}

func (s *Store) DeleteSecret(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.secrets, name)
	return nil
}

func (s *Store) ListSecrets(ctx context.Context) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	names := make([]string, 0, len(s.secrets))
	for n := range s.secrets {
		names = append(names, n)
	}
	sort.Strings(names)
	return names, nil
}

func (s *Store) RecordSyncRun(ctx context.Context, r ports.SyncRun) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runs = append(s.runs, r)
	return nil
}

func (s *Store) RecentSyncRuns(ctx context.Context, src domain.Source, limit int) ([]ports.SyncRun, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []ports.SyncRun
	for i := len(s.runs) - 1; i >= 0 && len(out) < limit; i-- {
		if s.runs[i].Source == src {
			out = append(out, s.runs[i])
		}
	}
	return out, nil
}

func (s *Store) LastSuccessfulSyncRun(ctx context.Context, src domain.Source) (ports.SyncRun, error) {
	if err := ctx.Err(); err != nil {
		return ports.SyncRun{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := len(s.runs) - 1; i >= 0; i-- {
		if s.runs[i].Source == src && s.runs[i].OK {
			return s.runs[i], nil
		}
	}
	return ports.SyncRun{}, domain.ErrNotFound
}

func (s *Store) Settings(ctx context.Context) (map[string]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]string, len(s.settings))
	for k, v := range s.settings {
		out[k] = v
	}
	return out, nil
}

func (s *Store) PutSetting(ctx context.Context, key, value string, _ time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settings[key] = value
	return nil
}

func (s *Store) ClearSettings(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settings = map[string]string{}
	return nil
}

func (s *Store) ClaimBrief(ctx context.Context, day string, at time.Time) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.briefs[day]; ok {
		return false, nil
	}
	s.briefs[day] = at
	return true, nil
}

func (s *Store) ReleaseBrief(ctx context.Context, day string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.briefs, day)
	return nil
}

func (s *Store) State(ctx context.Context, key string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.state[key]
	if !ok {
		return "", domain.ErrNotFound
	}
	return v, nil
}

func (s *Store) PutState(ctx context.Context, key, value string, _ time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state[key] = value
	return nil
}
