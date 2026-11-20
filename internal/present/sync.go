package present

import (
	"errors"
	"fmt"
	"strings"

	"heed/internal/domain"
	"heed/internal/ports"
)

func SourceName(s domain.Source) string {
	if s == domain.SourceBrone {
		return "Brone"
	}
	return string(s)
}

func SyncHint(src domain.Source, err error) string {
	name := SourceName(src)
	switch {
	case errors.Is(err, ports.ErrSourceAuth):
		return fmt.Sprintf("URL kalender %s kemungkinan sudah tidak berlaku. Buat URL baru di %s (Kalender → Ekspor kalender), lalu jalankan `heed secret set brone_ical_url`.", name, name)
	case errors.Is(err, ports.ErrSourceNotConfigured):
		return fmt.Sprintf("URL kalender %s belum diatur atau tidak valid. Jalankan `heed secret set brone_ical_url`.", name)
	case errors.Is(err, ports.ErrSourceUnavailable):
		return fmt.Sprintf("%s sedang tidak bisa dijangkau. Heed akan mencoba lagi secara otomatis.", name)
	default:
		return "Periksa log Heed untuk detailnya."
	}
}

func SyncFailingAlert(src domain.Source, failures int, cause error) string {
	return fmt.Sprintf("⚠️ Sinkronisasi %s gagal %d kali berturut-turut.\n%s\n%s",
		SourceName(src), failures, SyncHint(src, cause), Code(Truncate(cause.Error(), 300)))
}

func SyncRecoveredAlert(src domain.Source, failures int) string {
	return fmt.Sprintf("✅ Sinkronisasi %s kembali normal setelah %d kali gagal.", SourceName(src), failures)
}

func SyncCounts(r ports.SyncRun) string {
	return fmt.Sprintf("%d item · %d baru · %d diperbarui · %d dibuka kembali · %d dihapus",
		r.Fetched, r.Added, r.Updated, r.Reopened, r.Removed)
}

func Code(s string) string {
	return "`" + strings.ReplaceAll(s, "`", "'") + "`"
}
