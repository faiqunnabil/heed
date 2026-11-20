package present_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"heed/internal/domain"
	"heed/internal/ports"
	"heed/internal/present"
)

func TestSyncHint(t *testing.T) {
	wrap := func(kind error) error {
		return fmt.Errorf("fetch brone: %w", &ports.SourceError{Kind: kind, Msg: "brone: failed"})
	}
	cases := []struct {
		err  error
		want string
	}{
		{wrap(ports.ErrSourceAuth), "URL baru"},
		{wrap(ports.ErrSourceNotConfigured), "belum diatur"},
		{wrap(ports.ErrSourceUnavailable), "mencoba lagi"},
		{errors.New("disk full"), "log Heed"},
	}
	for _, c := range cases {
		if got := present.SyncHint(domain.SourceBrone, c.err); !strings.Contains(got, c.want) {
			t.Errorf("SyncHint(%v) = %q, want it to contain %q", c.err, got, c.want)
		}
	}
}

func TestSyncAlerts(t *testing.T) {
	cause := fmt.Errorf("fetch brone: %w", &ports.SourceError{Kind: ports.ErrSourceAuth, Msg: "brone: HTTP status 403"})
	msg := present.SyncFailingAlert(domain.SourceBrone, 3, cause)
	for _, want := range []string{"Brone", "3 kali", "URL baru", "HTTP status 403"} {
		if !strings.Contains(msg, want) {
			t.Errorf("failing alert %q does not contain %q", msg, want)
		}
	}
	if msg := present.SyncRecoveredAlert(domain.SourceBrone, 4); !strings.Contains(msg, "4 kali") || !strings.Contains(msg, "normal") {
		t.Errorf("recovered alert = %q", msg)
	}
}
