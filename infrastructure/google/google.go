// Package google implements the login with a Google account.
package google

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/settings"
)

// Issuer identifies Google as an OpenID provider.
const Issuer = "https://accounts.google.com"

const callbackPath = "/api/v1/google/callback"

// Settings returns the current platform settings by key.
type Settings func(ctx context.Context) (map[string]string, error)

// Client talks to an OpenID provider.
type Client struct {
	issuer   string
	settings Settings
	http     *http.Client

	mu       sync.Mutex
	provider *oidc.Provider
}

// New returns a client. It reads the settings for every login, so a change
// applies without a restart.
func New(issuer string, settings Settings) *Client {
	return &Client{issuer: issuer, settings: settings, http: &http.Client{Timeout: 10 * time.Second}}
}

// AuthURL returns the address to which the browser goes to log in.
func (c *Client) AuthURL(ctx context.Context, state, nonce, verifier string) (string, error) {
	config, _, err := c.config(ctx)
	if err != nil {
		return "", err
	}
	return config.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)), nil
}

// Subject exchanges the code and returns the ID of the Google account. It
// returns ErrGoogleRefused unless the ID token is valid, belongs to this login
// and has a verified email address.
func (c *Client) Subject(ctx context.Context, code, nonce, verifier string) (string, error) {
	config, provider, err := c.config(ctx)
	if err != nil {
		return "", err
	}
	ctx = oidc.ClientContext(ctx, c.http)
	token, err := config.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return "", fmt.Errorf("%w: exchange code: %w", identity.ErrGoogleRefused, err)
	}
	raw, _ := token.Extra("id_token").(string)
	// Checks the signature, issuer, audience and expiry.
	idToken, err := provider.VerifierContext(oidc.ClientContext(context.WithoutCancel(ctx), c.http),
		&oidc.Config{ClientID: config.ClientID, SupportedSigningAlgs: []string{oidc.RS256}}).Verify(ctx, raw)
	if err != nil {
		return "", fmt.Errorf("%w: %w", identity.ErrGoogleRefused, err)
	}
	var claims struct {
		EmailVerified bool `json:"email_verified"`
	}
	if err := idToken.Claims(&claims); err != nil {
		return "", fmt.Errorf("%w: %w", identity.ErrGoogleRefused, err)
	}
	if subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(nonce)) != 1 || !claims.EmailVerified || idToken.Subject == "" {
		return "", fmt.Errorf("%w: wrong nonce, unverified email or no subject", identity.ErrGoogleRefused)
	}
	return idToken.Subject, nil
}

func (c *Client) config(ctx context.Context) (*oauth2.Config, *oidc.Provider, error) {
	values, err := c.settings(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("load settings: %w", err)
	}
	for _, key := range []string{settings.PublicURL, settings.GoogleClientID, settings.GoogleClientSecret} {
		if values[key] == "" {
			return nil, nil, identity.ErrGoogleNotConfigured
		}
	}
	provider, err := c.discover(ctx)
	if err != nil {
		return nil, nil, err
	}
	return &oauth2.Config{
		ClientID:     values[settings.GoogleClientID],
		ClientSecret: values[settings.GoogleClientSecret],
		Endpoint:     provider.Endpoint(),
		RedirectURL:  values[settings.PublicURL] + callbackPath,
		Scopes:       []string{oidc.ScopeOpenID, "email"},
	}, provider, nil
}

// discover loads the addresses and keys of the provider once.
func (c *Client) discover(ctx context.Context) (*oidc.Provider, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.provider != nil {
		return c.provider, nil
	}
	// The provider keeps this context to fetch new keys later.
	provider, err := oidc.NewProvider(oidc.ClientContext(context.WithoutCancel(ctx), c.http), c.issuer)
	if err != nil {
		return nil, errors.Join(errors.New("google: provider is not available"), err)
	}
	c.provider = provider
	return provider, nil
}
