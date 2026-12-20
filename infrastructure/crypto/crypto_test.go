package crypto_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/infrastructure/crypto"
)

func TestPasswordHash(t *testing.T) {
	h := crypto.NewPasswordHasher(2)
	first, err := h.Hash(t.Context(), "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	second, err := h.Hash(t.Context(), "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(first, "$argon2id$v=19$m=65536,t=3,p=2$") || first == second {
		t.Errorf("hashes = %q, %q, want salted Argon2id", first, second)
	}
	for password, want := range map[string]bool{"correct horse": true, "wrong": false, "": false} {
		if got, err := h.Verify(t.Context(), password, first); got != want || err != nil {
			t.Errorf("Verify(%q) = %v, %v, want %v", password, got, err, want)
		}
	}
}

func TestVerifyRejectsMalformedHashes(t *testing.T) {
	h := crypto.NewPasswordHasher(1)
	for _, hash := range []string{
		"x", "$argon2i$v=19$m=65536,t=3,p=2$AAAA$AAAA", "$argon2id$v=19$m=65536,t=3,p=2$AAAA$",
		"$argon2id$v=19$m=4294967295,t=3,p=2$AAAAAAAAAAAAAAAAAAAAAA$AAAA", "$argon2id$v=19$m=65536,t=0,p=0$AAAA$AAAA",
	} {
		if ok, err := h.Verify(t.Context(), "x", hash); ok || err == nil {
			t.Errorf("Verify(%q) = %v, %v, want an error", hash, ok, err)
		}
	}
}

func TestVerifyWithoutAccountTakesAsLong(t *testing.T) {
	h := crypto.NewPasswordHasher(1)
	hash, err := h.Hash(t.Context(), "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	measure := func(hash string) time.Duration {
		best := time.Hour
		for range 3 {
			start := time.Now()
			if ok, err := h.Verify(t.Context(), "wrong", hash); ok || err != nil {
				t.Fatalf("Verify() = %v, %v", ok, err)
			}
			best = min(best, time.Since(start))
		}
		return best
	}
	if known, unknown := measure(hash), measure(""); unknown < known/2 {
		t.Errorf("unknown account took %v, known account %v", unknown, known)
	}
}

func TestHashingStopsWaitingWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := crypto.NewPasswordHasher(0).Hash(ctx, "x"); !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want context.Canceled", err)
	}
}

func key(fill byte) string {
	return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{fill}, 32))
}

func TestSecretBox(t *testing.T) {
	box, err := crypto.NewSecretBox(key(1))
	if err != nil {
		t.Fatal(err)
	}
	secret := []byte("client secret")
	first, second := box.Seal("google.client_secret", secret), box.Seal("google.client_secret", secret)
	if bytes.Contains(first, secret) || bytes.Equal(first, second) {
		t.Error("the secret is readable or the nonce repeats")
	}
	if got, err := box.Open("google.client_secret", first); err != nil || !bytes.Equal(got, secret) {
		t.Errorf("Open() = %q, %v", got, err)
	}

	other, err := crypto.NewSecretBox(key(2))
	if err != nil {
		t.Fatal(err)
	}
	changed := bytes.Clone(first)
	changed[len(changed)-1] ^= 1
	for name, open := range map[string]func() ([]byte, error){
		"other name": func() ([]byte, error) { return box.Open("smtp.password", first) },
		"other key":  func() ([]byte, error) { return other.Open("google.client_secret", first) },
		"changed":    func() ([]byte, error) { return box.Open("google.client_secret", changed) },
		"too short":  func() ([]byte, error) { return box.Open("google.client_secret", first[:5]) },
	} {
		if _, err := open(); !errors.Is(err, crypto.ErrDecrypt) {
			t.Errorf("%s: error = %v, want ErrDecrypt", name, err)
		}
	}
}

func TestSecretBoxRejectsWeakKeysWithoutQuotingThem(t *testing.T) {
	for _, bad := range []string{"", "not base64!", base64.StdEncoding.EncodeToString([]byte("sixteen bytes ok"))} {
		_, err := crypto.NewSecretBox(bad)
		if err == nil || bad != "" && strings.Contains(err.Error(), bad) {
			t.Errorf("NewSecretBox(%q) error = %v", bad, err)
		}
	}
}

func TestOneTimeToken(t *testing.T) {
	guard, token := crypto.NewOneTimeToken()
	if len(token) < 26 || !guard.Matches(token) || guard.Matches(token+"x") || guard.Matches("") {
		t.Errorf("token %q is not checked correctly", token)
	}
	var closed crypto.OneTimeToken
	if closed.Matches("") || closed.Matches(token) {
		t.Error("the zero value matches a token")
	}
}
