package secrets_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"ubot/internal/clock"
	"ubot/internal/config"
	"ubot/internal/domain"
	"ubot/internal/secrets"
	"ubot/internal/store/memory"
)

func newBox(t *testing.T) *secrets.Box {
	t.Helper()
	b, err := secrets.NewBox(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestBoxRoundTrip(t *testing.T) {
	b := newBox(t)
	blob, err := b.Seal("brone_ical_url", []byte("https://example.test/?token=abc"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(blob, []byte("token=abc")) {
		t.Fatal("ciphertext leaks plaintext")
	}
	got, err := b.Open("brone_ical_url", blob)
	if err != nil || string(got) != "https://example.test/?token=abc" {
		t.Fatalf("Open = %q, %v", got, err)
	}
}

func TestBoxNonceIsRandom(t *testing.T) {
	b := newBox(t)
	a, _ := b.Seal("x_secret", []byte("same"))
	c, _ := b.Seal("x_secret", []byte("same"))
	if bytes.Equal(a, c) {
		t.Fatal("two seals of the same value must differ")
	}
}

func TestBoxBindsNameAndDetectsTampering(t *testing.T) {
	b := newBox(t)
	blob, _ := b.Seal("name_a", []byte("value"))

	if _, err := b.Open("name_b", blob); err == nil {
		t.Error("blob must not open under another name")
	}
	tampered := append([]byte(nil), blob...)
	tampered[len(tampered)-1] ^= 0xff
	if _, err := b.Open("name_a", tampered); err == nil {
		t.Error("tampered blob must not open")
	}
	if _, err := b.Open("name_a", []byte("short")); err == nil {
		t.Error("short blob must not open")
	}
	other, _ := secrets.NewBox(bytes.Repeat([]byte{9}, 32))
	if _, err := other.Open("name_a", blob); err == nil {
		t.Error("blob must not open with another key")
	}
}

func TestNewBoxRejectsBadKeyLength(t *testing.T) {
	if _, err := secrets.NewBox(make([]byte, 16)); err == nil {
		t.Fatal("expected error for 16 byte key")
	}
}

func TestGenerateKeyIsUsable(t *testing.T) {
	k, err := secrets.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := config.DecodeKey(k)
	if err != nil {
		t.Fatalf("generated key not accepted by config: %v", err)
	}
	if _, err := secrets.NewBox(raw); err != nil {
		t.Fatal(err)
	}
}

func TestVault(t *testing.T) {
	ctx := context.Background()
	v := secrets.NewVault(newBox(t), memory.New(), clock.NewFake(time.Unix(1000, 0)))

	if _, err := v.Get(ctx, secrets.NameBroneICalURL); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	if err := v.Set(ctx, secrets.NameBroneICalURL, "https://x.test/?t=1"); err != nil {
		t.Fatal(err)
	}
	if got, err := v.Get(ctx, secrets.NameBroneICalURL); err != nil || got != "https://x.test/?t=1" {
		t.Fatalf("Get = %q, %v", got, err)
	}
	names, _ := v.Names(ctx)
	if len(names) != 1 || names[0] != secrets.NameBroneICalURL {
		t.Fatalf("Names = %v", names)
	}
	if err := v.Delete(ctx, secrets.NameBroneICalURL); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Get(ctx, secrets.NameBroneICalURL); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
}

func TestVaultValidation(t *testing.T) {
	ctx := context.Background()
	v := secrets.NewVault(newBox(t), memory.New(), clock.Real{})
	if err := v.Set(ctx, "Bad Name", "x"); err == nil {
		t.Error("invalid name accepted")
	}
	if err := v.Set(ctx, "good_name", ""); err == nil {
		t.Error("empty value accepted")
	}
}
