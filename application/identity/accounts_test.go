package identity_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	app "github.com/adirkuhn/b3core/application/identity"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/settings"
)

// accounts adds keys, members and settings to the world.
type accounts struct {
	*world
	keys     []identity.APIKey
	missing  bool
	ofUser   uuid.NullUUID
	members  []identity.User
	password string
	kept     [32]byte
	values   map[string]string
	keyTouch int
}

type (
	keyStore    struct{ *accounts }
	memberStore struct{ *accounts }
	valueStore  struct{ *accounts }
)

func (s keyStore) Create(_ context.Context, key identity.APIKey) error {
	s.keys = append(s.keys, key)
	return nil
}
func (s keyStore) CountValid(context.Context, uuid.UUID, time.Time) (int, error) {
	return len(s.keys), nil
}
func (s keyStore) List(_ context.Context, ofUser uuid.NullUUID, _ identity.Page) ([]identity.APIKey, error) {
	s.ofUser = ofUser
	return s.keys, nil
}
func (s keyStore) Delete(_ context.Context, _ uuid.UUID, ofUser uuid.NullUUID) (bool, error) {
	s.ofUser = ofUser
	return !s.missing, nil
}
func (s keyStore) Touch(context.Context, uuid.UUID, time.Time) error { s.keyTouch++; return nil }

func (s memberStore) Create(_ context.Context, u identity.User) error {
	s.members = append(s.members, u)
	return nil
}
func (s memberStore) List(context.Context, identity.Page) ([]identity.User, error) {
	return s.members, nil
}
func (s memberStore) RemoveMember(context.Context, uuid.UUID) (bool, error) { return !s.missing, nil }
func (s memberStore) SetPassword(_ context.Context, _ uuid.UUID, hash string) error {
	s.password = hash
	return nil
}
func (s memberStore) EndOtherSessions(_ context.Context, _ uuid.UUID, keep [32]byte) error {
	s.kept = keep
	return nil
}

func (a *accounts) IdentityByAPIKey(_ context.Context, hash [32]byte) (identity.KeyUse, bool, error) {
	for _, k := range a.keys {
		if k.TokenHash == hash {
			return identity.KeyUse{Identity: ana, KeyID: k.ID, Access: k.Access, LastUsedAt: k.LastUsedAt}, true, nil
		}
	}
	return identity.KeyUse{}, false, nil
}
func (s valueStore) All(context.Context) (map[string]string, error) { return s.values, nil }

var (
	ana    = identity.Identity{UserID: uuid.New(), TenantID: uuid.New(), Email: "ana@example.com", Role: identity.RoleOwner}
	member = identity.Identity{UserID: uuid.New(), TenantID: ana.TenantID, Email: "bia@example.com", Role: identity.RoleMember}
	origin = events.Origin{ActorURI: identity.URI(ana.UserID), CorrelationID: correlation}
)

func newAccounts() *accounts { return &accounts{world: newWorld()} }

func (a *accounts) apiKeys() *app.APIKeys { return app.NewAPIKeys(a, keyStore{a}, a, a) }
func (a *accounts) team() *app.Members    { return app.NewMembers(a, memberStore{a}, a, a, a) }

func TestCreateAPIKey(t *testing.T) {
	a := newAccounts()
	in := app.CreateAPIKeyInput{User: member, Name: "Sheet", Access: identity.ReadAccess, Days: 30, Origin: origin}
	key, token, err := a.apiKeys().Create(t.Context(), in)
	if err != nil || token == "" || len(a.keys) != 1 || a.keys[0].ID != key.ID {
		t.Fatalf("Create() = %+v, %v", key, err)
	}
	if !slices.Equal(a.eventTypes(), []string{"identity.api_key.created"}) || a.events[0].TenantID != member.TenantID {
		t.Errorf("events = %+v", a.events)
	}
	for len(a.keys) < identity.MaxAPIKeys {
		a.keys = append(a.keys, key)
	}
	if _, _, err := a.apiKeys().Create(t.Context(), in); !errors.Is(err, identity.ErrTooManyAPIKeys) {
		t.Errorf("one key too many: %v", err)
	}
}

func TestOnlyOwnersReachKeysOfOthers(t *testing.T) {
	for _, user := range []identity.Identity{ana, member} {
		a := newAccounts()
		want := uuid.NullUUID{UUID: user.UserID, Valid: user.Role != identity.RoleOwner}
		if !want.Valid {
			want.UUID = uuid.Nil
		}
		if _, err := a.apiKeys().List(t.Context(), user, identity.Page{Limit: 1}); err != nil || a.ofUser != want {
			t.Errorf("%s lists keys of %v, %v", user.Role, a.ofUser, err)
		}
		a.ofUser = uuid.NullUUID{}
		if err := a.apiKeys().Revoke(t.Context(), user, uuid.New(), origin); err != nil || a.ofUser != want {
			t.Errorf("%s revokes keys of %v, %v", user.Role, a.ofUser, err)
		}
		if !slices.Equal(a.eventTypes(), []string{"identity.api_key.revoked"}) {
			t.Errorf("events = %v", a.eventTypes())
		}
	}
	a := newAccounts()
	a.missing = true
	if err := a.apiKeys().Revoke(t.Context(), ana, uuid.New(), origin); !errors.Is(err, identity.ErrAPIKeyNotFound) || len(a.events) != 0 {
		t.Errorf("unknown key: %v, events %v", err, a.eventTypes())
	}
}

func TestAuthenticateKey(t *testing.T) {
	a := newAccounts()
	_, token, err := a.apiKeys().Create(t.Context(), app.CreateAPIKeyInput{User: ana, Name: "x", Access: identity.WriteAccess, Days: 1, Origin: origin})
	if err != nil {
		t.Fatal(err)
	}
	authenticate := app.NewAuthenticateKey(a, a, keyStore{a}, valueStore{a}, a)
	grant, err := authenticate.Execute(t.Context(), token)
	if err != nil || grant.Identity != ana || !grant.MayWrite || !grant.MarketData || grant.RequestsPerMinute != 120 || a.keyTouch != 1 {
		t.Errorf("grant = %+v, %v, touched %d", grant, err, a.keyTouch)
	}
	a.values = map[string]string{settings.APIMarketData: "off", settings.APIRequestsPerMinute: "5"}
	a.keys[0].LastUsedAt, a.keys[0].Access = new(now.Add(-time.Minute)), identity.ReadAccess
	grant, err = authenticate.Execute(t.Context(), token)
	if err != nil || grant.MayWrite || grant.MarketData || grant.RequestsPerMinute != 5 || a.keyTouch != 1 {
		t.Errorf("grant = %+v, %v, touched %d", grant, err, a.keyTouch)
	}
	a.keys[0].Access = identity.RealtimeAccess
	if grant, err = authenticate.Execute(t.Context(), token); err != nil || !grant.Realtime || grant.MayWrite {
		t.Errorf("realtime grant = %+v, %v", grant, err)
	}
	for _, wrong := range []string{"", "b3k_x", token[:len(token)-1] + "!"} {
		if _, err := authenticate.Execute(t.Context(), wrong); !errors.Is(err, identity.ErrNotAuthenticated) {
			t.Errorf("%q: %v", wrong, err)
		}
	}
}

func TestMembersAreForOwners(t *testing.T) {
	a := newAccounts()
	in := app.CreateMemberInput{User: member, Email: "c@example.com", Password: password, Origin: origin}
	if _, err := a.team().Create(t.Context(), in); !errors.Is(err, identity.ErrNotOwner) {
		t.Errorf("create: %v", err)
	}
	if _, err := a.team().List(t.Context(), member, identity.Page{}); !errors.Is(err, identity.ErrNotOwner) {
		t.Errorf("list: %v", err)
	}
	if err := a.team().Remove(t.Context(), member, ana.UserID, origin); !errors.Is(err, identity.ErrNotOwner) {
		t.Errorf("remove: %v", err)
	}
	if len(a.members)+len(a.events)+len(a.scopes) != 0 {
		t.Error("a member changed something")
	}
}

func TestOwnerManagesMembers(t *testing.T) {
	a := newAccounts()
	created, err := a.team().Create(t.Context(), app.CreateMemberInput{User: ana, Email: "C@example.com", Password: password, Origin: origin})
	if err != nil || len(a.members) != 1 {
		t.Fatal(created, err)
	}
	if m := a.members[0]; m.Role != identity.RoleMember || m.PlatformAdmin || m.TenantID != ana.TenantID || m.Email != "c@example.com" || m.PasswordHash != "hash:"+password {
		t.Errorf("member = %+v", m)
	}
	if err := a.team().Remove(t.Context(), ana, created.ID, origin); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(a.eventTypes(), []string{"identity.user.created", "identity.user.removed"}) {
		t.Errorf("events = %v", a.eventTypes())
	}
	a.missing = true
	if err := a.team().Remove(t.Context(), ana, created.ID, origin); !errors.Is(err, identity.ErrUserNotFound) {
		t.Errorf("unknown member: %v", err)
	}
	for _, in := range []app.CreateMemberInput{{User: ana, Email: "x", Password: password}, {User: ana, Email: "d@example.com", Password: "short"}} {
		if _, err := a.team().Create(t.Context(), in); err == nil {
			t.Errorf("%+v was accepted", in)
		}
	}
}

func TestChangePassword(t *testing.T) {
	const next = "another horse battery"
	a := newAccounts()
	change := func(current, next string) error {
		return app.NewChangePassword(a, a, a, a, memberStore{a}, a, a).Execute(t.Context(),
			app.ChangePasswordInput{User: ana, Current: current, New: next, SessionToken: "mine", Address: "192.0.2.1", Origin: origin})
	}
	if err := change("wrong", next); !errors.Is(err, identity.ErrWrongPassword) || a.password != "" {
		t.Errorf("wrong password: %v", err)
	}
	if err := change(password, "short"); !errors.Is(err, identity.ErrInvalidPassword) {
		t.Errorf("weak password: %v", err)
	}
	if err := change(password, next); err != nil || a.password != "hash:"+next || a.kept != identity.HashToken("mine") {
		t.Errorf("password = %q, %v", a.password, err)
	}
	if !slices.Equal(a.eventTypes(), []string{"identity.user.password_changed"}) {
		t.Errorf("events = %v", a.eventTypes())
	}
	a.blocked = true
	if err := change(password, next); !errors.Is(err, identity.ErrTooManyAttempts) {
		t.Errorf("after too many attempts: %v", err)
	}
}

func TestOpenTenant(t *testing.T) {
	a := newAccounts()
	out, err := app.NewOpenTenant(a, a, a, userStore{a.world}, a, a).Execute(t.Context(),
		app.OpenTenantInput{TenantName: "Beta", Email: "Bob@example.com", Password: password, Origin: origin})
	if err != nil || len(a.users) != 1 || len(a.tenants) != 1 {
		t.Fatal(out, err)
	}
	if u := a.users[0]; u.PlatformAdmin || u.Role != identity.RoleOwner || u.TenantID != out.TenantID || u.TenantID == ana.TenantID || u.Email != "bob@example.com" {
		t.Errorf("owner = %+v", u)
	}
	if a.tenants[0].Name != "Beta" || a.tenants[0].Origin != origin || !slices.Equal(a.eventTypes(), []string{"identity.user.created"}) {
		t.Errorf("tenant = %+v, events = %v", a.tenants[0], a.eventTypes())
	}
}
