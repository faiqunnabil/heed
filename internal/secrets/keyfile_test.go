package secrets_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"heed/internal/secrets"
)

func TestLoadOrCreateKeyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keys", "heed.key")

	first, created, err := secrets.LoadOrCreateKeyFile(path)
	if err != nil || !created || len(first) != 32 {
		t.Fatalf("first call: len=%d created=%v err=%v", len(first), created, err)
	}
	again, created, err := secrets.LoadOrCreateKeyFile(path)
	if err != nil || created || !bytes.Equal(first, again) {
		t.Fatalf("second call must reuse the key: created=%v err=%v", created, err)
	}
	if _, err := secrets.NewBox(again); err != nil {
		t.Fatal(err)
	}
}

func TestLoadOrCreateKeyFileRejectsCorruptKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "heed.key")
	if err := os.WriteFile(path, []byte("not a key"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := secrets.LoadOrCreateKeyFile(path); err == nil {
		t.Fatal("a corrupt key file must not be replaced silently")
	}
}
