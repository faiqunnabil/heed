// Package secrets encrypts user credentials at rest.
//
// Values are sealed with AES-256-GCM. The secret's name is bound to the
// ciphertext as additional authenticated data, so a blob copied under a
// different name fails to decrypt. The key is never stored next to the data:
// it is supplied through the environment (UBOT_ENCRYPTION_KEY).
package secrets

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"time"

	"ubot/internal/clock"
)

// Well known secret names.
const (
	// NameBroneICalURL is the private Moodle calendar export URL (contains an auth token).
	NameBroneICalURL = "brone_ical_url"
)

var nameRe = regexp.MustCompile(`^[a-z][a-z0-9_]{1,63}$`)

// ValidName reports whether name is an acceptable secret name.
func ValidName(name string) bool { return nameRe.MatchString(name) }

// GenerateKey returns a new random key, base64 encoded.
func GenerateKey() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate key: %w", err)
	}
	return base64.StdEncoding.EncodeToString(b), nil
}

// Box seals and opens values.
type Box struct{ aead cipher.AEAD }

// NewBox creates a Box from a 32 byte key.
func NewBox(key []byte) (*Box, error) {
	if len(key) != 32 {
		return nil, errors.New("secrets: key must be 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("secrets: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("secrets: %w", err)
	}
	return &Box{aead: aead}, nil
}

// Seal encrypts plaintext. The result is nonce || ciphertext.
func (b *Box) Seal(name string, plaintext []byte) ([]byte, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("secrets: nonce: %w", err)
	}
	return b.aead.Seal(nonce, nonce, plaintext, []byte(name)), nil
}

// Open decrypts a blob produced by Seal under the same name.
func (b *Box) Open(name string, blob []byte) ([]byte, error) {
	n := b.aead.NonceSize()
	if len(blob) < n+b.aead.Overhead() {
		return nil, errors.New("secrets: ciphertext too short")
	}
	pt, err := b.aead.Open(nil, blob[:n], blob[n:], []byte(name))
	if err != nil {
		return nil, errors.New("secrets: cannot decrypt (wrong UBOT_ENCRYPTION_KEY or corrupted data)")
	}
	return pt, nil
}

// Store persists opaque encrypted blobs.
type Store interface {
	GetSecret(ctx context.Context, name string) ([]byte, error) // domain.ErrNotFound if absent
	PutSecret(ctx context.Context, name string, blob []byte, at time.Time) error
	DeleteSecret(ctx context.Context, name string) error
	ListSecrets(ctx context.Context) ([]string, error)
}

// Vault stores named secrets encrypted.
type Vault struct {
	box   *Box
	store Store
	clock clock.Clock
}

// NewVault creates a Vault.
func NewVault(box *Box, store Store, clk clock.Clock) *Vault {
	return &Vault{box: box, store: store, clock: clk}
}

// Set encrypts and stores value under name.
func (v *Vault) Set(ctx context.Context, name, value string) error {
	if !ValidName(name) {
		return fmt.Errorf("invalid secret name %q (use lowercase letters, digits and underscores)", name)
	}
	if value == "" {
		return errors.New("secret value must not be empty")
	}
	blob, err := v.box.Seal(name, []byte(value))
	if err != nil {
		return err
	}
	return v.store.PutSecret(ctx, name, blob, v.clock.Now())
}

// Get returns the decrypted value or domain.ErrNotFound.
func (v *Vault) Get(ctx context.Context, name string) (string, error) {
	blob, err := v.store.GetSecret(ctx, name)
	if err != nil {
		return "", err
	}
	pt, err := v.box.Open(name, blob)
	if err != nil {
		return "", err
	}
	return string(pt), nil
}

// Delete removes a secret.
func (v *Vault) Delete(ctx context.Context, name string) error {
	return v.store.DeleteSecret(ctx, name)
}

// Names lists stored secret names (never values).
func (v *Vault) Names(ctx context.Context) ([]string, error) { return v.store.ListSecrets(ctx) }
