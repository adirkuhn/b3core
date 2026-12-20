package identity_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	app "github.com/adirkuhn/b3core/application/identity"
	"github.com/adirkuhn/b3core/domain/identity"
)

func (w *world) LoginByGoogle(_ context.Context, subject string) (identity.Login, bool, error) {
	if w.login == nil || subject != "linked" {
		return identity.Login{}, false, nil
	}
	return *w.login, true, nil
}

func (w *world) LinkGoogle(_ context.Context, userID uuid.UUID, subject string) error {
	w.linked = append(w.linked, userID.String()+" "+subject)
	return w.linkErr
}

func TestLogInWithGoogle(t *testing.T) {
	w := newWorld()
	logIn := app.NewLogInWithGoogle(w, w, sessionStore{w}, w, w)
	out, err := logIn.Execute(t.Context(), app.GoogleInput{Subject: "linked", CorrelationID: correlation})
	if err != nil || w.sessions[identity.HashSessionToken(out.Token)].UserID != w.login.UserID ||
		!slices.Equal(w.eventTypes(), []string{"identity.session.started"}) {
		t.Errorf("out = %+v, %v, events = %v", out, err, w.eventTypes())
	}
	if _, err := logIn.Execute(t.Context(), app.GoogleInput{Subject: "other"}); !errors.Is(err, identity.ErrGoogleNotLinked) || len(w.sessions) != 1 {
		t.Errorf("unknown account: %v", err)
	}
}

func TestLinkGoogle(t *testing.T) {
	user := identity.Identity{UserID: uuid.New(), TenantID: uuid.New()}
	w := newWorld()
	link := app.NewLinkGoogle(w, userStore{w}, w, w)
	input := app.LinkGoogleInput{Identity: user, Subject: "s", CorrelationID: correlation}
	if err := link.Execute(t.Context(), input); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(w.linked, []string{user.UserID.String() + " s"}) || !slices.Equal(w.scopes, []uuid.UUID{user.TenantID}) ||
		!slices.Equal(w.eventTypes(), []string{"identity.user.google_linked"}) {
		t.Errorf("linked = %v, scopes = %v, events = %v", w.linked, w.scopes, w.eventTypes())
	}
	w.linkErr = identity.ErrGoogleTaken
	if err := link.Execute(t.Context(), input); !errors.Is(err, identity.ErrGoogleTaken) || len(w.events) != 1 {
		t.Errorf("error = %v, events = %d", err, len(w.events))
	}
}
