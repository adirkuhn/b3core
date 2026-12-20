package postgres_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	app "github.com/adirkuhn/b3core/application/identity"
	"github.com/adirkuhn/b3core/application/tenancy"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/infrastructure/crypto"
	"github.com/adirkuhn/b3core/infrastructure/postgres"
	"github.com/adirkuhn/b3core/infrastructure/postgres/pgtest"
	"github.com/adirkuhn/b3core/infrastructure/ratelimit"
	"github.com/adirkuhn/b3core/internal/eventrecord"
)

type noSettings struct{}

func (noSettings) All(context.Context) (map[string]string, error) { return nil, nil }

func originOf(user identity.Identity) events.Origin {
	return events.Origin{ActorURI: identity.URI(user.UserID), CorrelationID: uuid.New()}
}

// openTenant creates a tenant and returns its owner.
func openTenant(t *testing.T, password string) identity.Identity {
	t.Helper()
	db, err := postgres.Open(pgtest.RoleDSN(t, pgtest.AdminRole))
	if err != nil {
		t.Fatal(err)
	}
	tx, recorder, clock := postgres.NewTransactor(db), eventrecord.Recorder{}, systemClock{}
	email := uuid.NewString() + "@example.com"
	out, err := app.NewOpenTenant(crypto.NewPasswordHasher(1), tx, tenancy.NewCreateTenant(tx, postgres.TenantRepository{}, recorder, clock),
		postgres.UserRepository{}, recorder, clock).Execute(t.Context(), app.OpenTenantInput{TenantName: "Acme", Email: email, Password: password,
		Origin: events.Origin{ActorURI: "urn:b3lab:system", CorrelationID: uuid.New()}})
	if err != nil {
		t.Fatal(err)
	}
	tenants, err := postgres.NewTenantQueries(db).List(t.Context(), uuid.NullUUID{}, 100)
	if err != nil || tenants[0].ID != out.TenantID {
		t.Errorf("newest tenant = %+v, %v", tenants, err)
	}
	for _, found := range tenants {
		if found.ID == settings.SystemTenant {
			t.Error("the system tenant is no customer")
		}
	}
	return identity.Identity{UserID: out.UserID, TenantID: out.TenantID, Email: email, Role: identity.RoleOwner}
}

func TestAccounts(t *testing.T) {
	const password = "correct horse battery"
	ctx := t.Context()
	db := openApp(t)
	tx, recorder, clock, hasher := postgres.NewTransactor(db), eventrecord.Recorder{}, systemClock{}, crypto.NewPasswordHasher(1)
	directory, limiter := postgres.NewDirectory(db), ratelimit.NewLogins(time.Now)
	team := app.NewMembers(tx, postgres.MemberRepository{}, hasher, recorder, clock)
	keys := app.NewAPIKeys(tx, postgres.APIKeyRepository{}, recorder, clock)
	authenticate := app.NewAuthenticateKey(directory, tx, postgres.APIKeyRepository{}, noSettings{}, clock)

	owner, stranger := openTenant(t, password), openTenant(t, password)
	created, err := team.Create(ctx, app.CreateMemberInput{User: owner, Email: uuid.NewString() + "@example.com", Password: password, Origin: originOf(owner)})
	if err != nil {
		t.Fatal(err)
	}
	member := identity.Identity{UserID: created.ID, TenantID: owner.TenantID, Email: created.Email, Role: identity.RoleMember}
	if found, err := team.List(ctx, owner, identity.Page{Limit: 10}); err != nil || len(found) != 2 || found[0].ID != member.UserID {
		t.Errorf("List() = %+v, %v", found, err)
	}

	key, token, err := keys.Create(ctx, app.CreateAPIKeyInput{User: member, Name: "Sheet", Access: identity.WriteAccess, Days: 1, Origin: originOf(member)})
	if err != nil {
		t.Fatal(err)
	}
	grant, err := authenticate.Execute(ctx, token)
	if err != nil || grant.Identity != member || grant.KeyID != key.ID || !grant.MayWrite || !grant.MarketData {
		t.Errorf("grant = %+v, %v", grant, err)
	}

	t.Run("keys have an owner", func(t *testing.T) {
		ids := func(user identity.Identity) (found []uuid.UUID) {
			list, err := keys.List(ctx, user, identity.Page{Limit: 10})
			if err != nil {
				t.Fatal(err)
			}
			for _, k := range list {
				found = append(found, k.ID)
				if k.Email != member.Email || k.LastUsedAt == nil || k.TokenHash != [32]byte{} {
					t.Errorf("key = %+v", k)
				}
			}
			return found
		}
		if !slices.Equal(ids(member), []uuid.UUID{key.ID}) || !slices.Equal(ids(owner), []uuid.UUID{key.ID}) || len(ids(stranger)) != 0 {
			t.Error("wrong users see the key")
		}
		ownerKey, _, err := keys.Create(ctx, app.CreateAPIKeyInput{User: owner, Name: "x", Access: identity.ReadAccess, Days: 1, Origin: originOf(owner)})
		if err != nil {
			t.Fatal(err)
		}
		for name, revoke := range map[string]error{
			"member": keys.Revoke(ctx, member, ownerKey.ID, originOf(member)), "stranger": keys.Revoke(ctx, stranger, ownerKey.ID, originOf(stranger)),
		} {
			if !errors.Is(revoke, identity.ErrAPIKeyNotFound) {
				t.Errorf("%s revoked the key of the owner: %v", name, revoke)
			}
		}
		if err := keys.Revoke(ctx, owner, ownerKey.ID, originOf(owner)); err != nil {
			t.Error(err)
		}
	})

	t.Run("expired keys", func(t *testing.T) {
		_, old, err := keys.Create(ctx, app.CreateAPIKeyInput{User: member, Name: "old", Access: identity.ReadAccess, Days: 1, Origin: originOf(member)})
		if err != nil {
			t.Fatal(err)
		}
		_, err = pgtest.ConnectAsAdmin(t).Exec(ctx, `UPDATE api_keys SET created_at = now() - interval '2 days', expires_at = now() - interval '1 second'
			WHERE name = 'old' AND user_id = $1`, member.UserID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := authenticate.Execute(ctx, old); !errors.Is(err, identity.ErrNotAuthenticated) {
			t.Errorf("expired key: %v", err)
		}
	})

	t.Run("password change", func(t *testing.T) {
		logIn := app.NewLogIn(directory, hasher, limiter, tx, postgres.SessionRepository{}, recorder, clock)
		sessions := app.NewAuthenticate(directory, tx, postgres.SessionRepository{}, clock)
		var tokens [2]string
		for i := range tokens {
			out, err := logIn.Execute(ctx, app.LogInInput{Email: member.Email, Password: password, CorrelationID: uuid.New()})
			if err != nil {
				t.Fatal(err)
			}
			tokens[i] = out.Token
		}
		err := app.NewChangePassword(directory, hasher, limiter, tx, postgres.MemberRepository{}, recorder, clock).Execute(ctx, app.ChangePasswordInput{
			User: member, Current: password, New: "another horse battery", SessionToken: tokens[0], Origin: originOf(member)})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := sessions.Execute(ctx, tokens[0]); err != nil {
			t.Errorf("own session: %v", err)
		}
		if _, err := sessions.Execute(ctx, tokens[1]); !errors.Is(err, identity.ErrNotAuthenticated) {
			t.Errorf("other session: %v", err)
		}
		if _, err := logIn.Execute(ctx, app.LogInInput{Email: member.Email, Password: password, CorrelationID: uuid.New()}); !errors.Is(err, identity.ErrInvalidCredentials) {
			t.Errorf("old password: %v", err)
		}
	})

	t.Run("removal", func(t *testing.T) {
		for name, tt := range map[string]struct {
			user identity.Identity
			id   uuid.UUID
		}{"owner": {owner, owner.UserID}, "other tenant": {stranger, member.UserID}} {
			if err := team.Remove(ctx, tt.user, tt.id, originOf(tt.user)); !errors.Is(err, identity.ErrUserNotFound) {
				t.Errorf("%s: %v", name, err)
			}
		}
		// The database keeps owners even when the application asks.
		if n := deletedAsApp(t, owner); n != 0 {
			t.Errorf("the app role deleted %d owners", n)
		}
		if err := team.Remove(ctx, owner, member.UserID, originOf(owner)); err != nil {
			t.Fatal(err)
		}
		if _, err := authenticate.Execute(ctx, token); !errors.Is(err, identity.ErrNotAuthenticated) {
			t.Errorf("key of a removed member: %v", err)
		}
	})
}

func deletedAsApp(t *testing.T, user identity.Identity) int64 {
	t.Helper()
	tx := openApp(t).Begin()
	defer tx.Rollback()
	if err := tx.Exec("SELECT set_config('app.current_tenant', ?, true)", user.TenantID.String()).Error; err != nil {
		t.Fatal(err)
	}
	deleted := tx.Exec("DELETE FROM users WHERE id = ?", user.UserID)
	if deleted.Error != nil {
		t.Fatal(deleted.Error)
	}
	return deleted.RowsAffected
}
