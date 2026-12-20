package google_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"crypto"

	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/infrastructure/google"
)

func b64(v any) string {
	data, ok := v.([]byte)
	if !ok {
		data, _ = json.Marshal(v)
	}
	return base64.RawURLEncoding.EncodeToString(data)
}

// issuer is an OpenID provider that signs whatever claims a test wants.
type issuer struct {
	*httptest.Server
	key, signWith *rsa.PrivateKey
	algorithm     string
	claims        map[string]any
	form          url.Values
}

func newIssuer(t *testing.T) *issuer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	i := &issuer{key: key, signWith: key, algorithm: "RS256"}
	mux := http.NewServeMux()
	reply := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, map[string]any{"issuer": i.URL, "authorization_endpoint": i.URL + "/auth", "token_endpoint": i.URL + "/token",
			"jwks_uri": i.URL + "/keys", "id_token_signing_alg_values_supported": []string{"RS256"}})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, map[string]any{"keys": []any{map[string]any{"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "1",
			"n": b64(key.N.Bytes()), "e": b64(big.NewInt(int64(key.E)).Bytes())}}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		i.form = r.Form
		unsigned := b64(map[string]any{"alg": i.algorithm, "kid": "1"}) + "." + b64(i.claims)
		digest := sha256.Sum256([]byte(unsigned))
		signature, _ := rsa.SignPKCS1v15(rand.Reader, i.signWith, crypto.SHA256, digest[:])
		if i.algorithm == "none" {
			signature = nil
		}
		reply(w, map[string]any{"access_token": "a", "token_type": "Bearer", "id_token": unsigned + "." + b64(signature)})
	})
	i.Server = httptest.NewServer(mux)
	t.Cleanup(i.Close)
	i.claims = map[string]any{"iss": i.URL, "aud": "client", "sub": "google-user", "nonce": "nonce",
		"email_verified": true, "exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix()}
	return i
}

func configured(context.Context) (map[string]string, error) {
	return map[string]string{settings.PublicURL: "https://b3.example.com", settings.GoogleClientID: "client", settings.GoogleClientSecret: "s3cret"}, nil
}

func TestAuthURL(t *testing.T) {
	i := newIssuer(t)
	got, err := google.New(i.URL, configured).AuthURL(t.Context(), "state", "nonce", "verifier")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(got)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256([]byte("verifier"))
	for key, want := range map[string]string{"client_id": "client", "state": "state", "nonce": "nonce", "response_type": "code",
		"redirect_uri": "https://b3.example.com/api/v1/google/callback", "code_challenge_method": "S256", "code_challenge": b64(digest[:])} {
		if u.Query().Get(key) != want {
			t.Errorf("%s = %q, want %q", key, u.Query().Get(key), want)
		}
	}
}

func TestExchange(t *testing.T) {
	i := newIssuer(t)
	subject, err := google.New(i.URL, configured).Subject(t.Context(), "code", "nonce", "verifier")
	if subject != "google-user" || err != nil {
		t.Fatalf("Subject() = %q, %v", subject, err)
	}
	if i.form.Get("code") != "code" || i.form.Get("code_verifier") != "verifier" {
		t.Errorf("token request = %v", i.form)
	}
}

func TestBadTokensAreRefused(t *testing.T) {
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*issuer){
		"other nonce":      func(i *issuer) { i.claims["nonce"] = "x" },
		"other audience":   func(i *issuer) { i.claims["aud"] = "x" },
		"other issuer":     func(i *issuer) { i.claims["iss"] = "https://evil.example" },
		"expired":          func(i *issuer) { i.claims["exp"] = time.Now().Add(-time.Hour).Unix() },
		"unverified email": func(i *issuer) { i.claims["email_verified"] = false },
		"no subject":       func(i *issuer) { i.claims["sub"] = "" },
		"other key":        func(i *issuer) { i.signWith = other },
		"unsigned":         func(i *issuer) { i.algorithm = "none" },
	} {
		t.Run(name, func(t *testing.T) {
			i := newIssuer(t)
			i.claims = maps.Clone(i.claims)
			change(i)
			if subject, err := google.New(i.URL, configured).Subject(t.Context(), "code", "nonce", "verifier"); subject != "" || !errors.Is(err, identity.ErrGoogleRefused) {
				t.Errorf("Subject() = %q, %v", subject, err)
			}
		})
	}
}

func TestMissingSettings(t *testing.T) {
	for _, missing := range []string{settings.PublicURL, settings.GoogleClientID, settings.GoogleClientSecret} {
		client := google.New("http://unused.invalid", func(ctx context.Context) (map[string]string, error) {
			values, err := configured(ctx)
			delete(values, missing)
			return values, err
		})
		if _, err := client.AuthURL(t.Context(), "s", "n", "v"); !errors.Is(err, identity.ErrGoogleNotConfigured) {
			t.Errorf("without %s: %v", missing, err)
		}
	}
	failure := fmt.Errorf("database down")
	client := google.New("http://unused.invalid", func(context.Context) (map[string]string, error) { return nil, failure })
	if _, err := client.AuthURL(t.Context(), "s", "n", "v"); !errors.Is(err, failure) {
		t.Errorf("error = %v", err)
	}
}
