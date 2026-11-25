package app

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"

	"heed/internal/clock"
	"heed/internal/domain"
	"heed/internal/ports"
)

const (
	stateChannelID = "discord.channel_id"
	stateOwnerID   = "discord.owner_id"
)

var (
	ErrBindingFixed        = errors.New("the channel and owner are fixed by the environment")
	ErrInvalidFeedURL      = errors.New("not an https calendar URL")
	ErrConnectedSyncFailed = errors.New("calendar saved but the first sync failed")
)

type Binding struct {
	ChannelID string
	OwnerID   string
}

func (b Binding) Bound() bool { return b.ChannelID != "" && b.OwnerID != "" }

type BindingService struct {
	store ports.StateStore
	fixed Binding
	clock clock.Clock

	mu      sync.RWMutex
	current Binding
}

func NewBindingService(store ports.StateStore, fixed Binding, clk clock.Clock) *BindingService {
	return &BindingService{store: store, fixed: fixed, clock: clk, current: fixed}
}

func (s *BindingService) Fixed() bool { return s.fixed.Bound() }

func (s *BindingService) Load(ctx context.Context) (Binding, error) {
	if s.Fixed() {
		return s.fixed, nil
	}
	var b Binding
	for key, dst := range map[string]*string{stateChannelID: &b.ChannelID, stateOwnerID: &b.OwnerID} {
		v, err := s.store.State(ctx, key)
		switch {
		case errors.Is(err, domain.ErrNotFound):
		case err != nil:
			return Binding{}, fmt.Errorf("load binding: %w", err)
		default:
			*dst = v
		}
	}
	s.mu.Lock()
	s.current = b
	s.mu.Unlock()
	return b, nil
}

func (s *BindingService) Current() Binding {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.current
}

func (s *BindingService) Bind(ctx context.Context, b Binding) error {
	if s.Fixed() {
		return ErrBindingFixed
	}
	if !b.Bound() {
		return errors.New("channel and owner are required")
	}
	now := s.clock.Now()
	if err := s.store.PutState(ctx, stateChannelID, b.ChannelID, now); err != nil {
		return fmt.Errorf("save binding: %w", err)
	}
	if err := s.store.PutState(ctx, stateOwnerID, b.OwnerID, now); err != nil {
		return fmt.Errorf("save binding: %w", err)
	}
	s.mu.Lock()
	s.current = b
	s.mu.Unlock()
	return nil
}

const setupAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func NewSetupCode() (string, error) {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate setup code: %w", err)
	}
	code := make([]byte, 0, 9)
	for i, b := range buf {
		if i == 4 {
			code = append(code, '-')
		}
		code = append(code, setupAlphabet[int(b)%len(setupAlphabet)])
	}
	return string(code), nil
}

func SetupCodeMatches(want, got string) bool {
	normalize := func(s string) string {
		return strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(s), "-", ""))
	}
	return want != "" && normalize(want) == normalize(got)
}

type SecretWriter interface {
	Set(ctx context.Context, name, value string) error
}

type FeedTester func(ctx context.Context, url string) error

type Connector struct {
	secretName string
	test       FeedTester
	secrets    SecretWriter
	syncer     *Syncer
}

func NewConnector(secretName string, test FeedTester, secrets SecretWriter, syncer *Syncer) *Connector {
	return &Connector{secretName: secretName, test: test, secrets: secrets, syncer: syncer}
}

func (c *Connector) Connect(ctx context.Context, raw string) (SyncReport, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return SyncReport{}, ErrInvalidFeedURL
	}
	if err := c.test(ctx, raw); err != nil {
		return SyncReport{}, err
	}
	if err := c.secrets.Set(ctx, c.secretName, raw); err != nil {
		return SyncReport{}, fmt.Errorf("save calendar URL: %w", err)
	}
	rep, err := c.syncer.Run(ctx)
	if err != nil {
		return rep, fmt.Errorf("%w: %w", ErrConnectedSyncFailed, err)
	}
	return rep, nil
}

var ErrMissingLogin = errors.New("a username and password, or a mobile key, is required")

type MobileAuth interface {
	Login(ctx context.Context, username, password string) (string, error)
	Verify(ctx context.Context, token string) (string, error)
	NormalizeKey(input string) string
	LaunchURL() string
}

type SubmissionLinker struct {
	secretName string
	auth       MobileAuth
	secrets    SecretWriter
	syncer     *Syncer
}

func NewSubmissionLinker(secretName string, auth MobileAuth, secrets SecretWriter, syncer *Syncer) *SubmissionLinker {
	return &SubmissionLinker{secretName: secretName, auth: auth, secrets: secrets, syncer: syncer}
}

func (l *SubmissionLinker) LaunchURL() string { return l.auth.LaunchURL() }

func (l *SubmissionLinker) Link(ctx context.Context, username, password, key string) (SyncReport, error) {
	token := l.auth.NormalizeKey(key)
	if token == "" {
		username = strings.TrimSpace(username)
		if username == "" || password == "" {
			return SyncReport{}, ErrMissingLogin
		}
		var err error
		if token, err = l.auth.Login(ctx, username, password); err != nil {
			return SyncReport{}, err
		}
	}
	if _, err := l.auth.Verify(ctx, token); err != nil {
		return SyncReport{}, err
	}
	if err := l.secrets.Set(ctx, l.secretName, token); err != nil {
		return SyncReport{}, fmt.Errorf("save mobile key: %w", err)
	}
	rep, err := l.syncer.Run(ctx)
	if err != nil {
		return rep, fmt.Errorf("%w: %w", ErrConnectedSyncFailed, err)
	}
	return rep, nil
}
