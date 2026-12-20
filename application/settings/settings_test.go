package settings_test

import (
	"context"
	"errors"
	"maps"
	"testing"
	"time"

	"github.com/google/uuid"

	app "github.com/adirkuhn/b3core/application/settings"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/settings"
)

var origin = events.Origin{ActorURI: "urn:b3lab:user:x", CorrelationID: uuid.New()}

type fakes struct {
	values map[string]string
	events []events.Event
	tenant uuid.UUID
}

func (f *fakes) WithTenant(ctx context.Context, id uuid.UUID, fn func(context.Context) error) error {
	f.tenant = id
	return fn(ctx)
}
func (f *fakes) All(context.Context) (map[string]string, error) { return maps.Clone(f.values), nil }
func (f *fakes) Save(_ context.Context, d settings.Definition, value string) error {
	f.values[d.Key] = value
	return nil
}
func (f *fakes) Delete(_ context.Context, key string) (bool, error) {
	_, ok := f.values[key]
	delete(f.values, key)
	return ok, nil
}
func (f *fakes) Record(_ context.Context, e events.Event) error {
	f.events = append(f.events, e)
	return nil
}
func (f *fakes) Now() time.Time { return time.Now() }

func TestListHidesSecrets(t *testing.T) {
	f := &fakes{values: map[string]string{settings.GoogleClientID: "id", settings.GoogleClientSecret: "hidden"}}
	list, err := app.NewListSettings(f, f).Execute(t.Context())
	if err != nil || f.tenant != settings.SystemTenant || len(list) != len(settings.Definitions()) {
		t.Fatalf("list = %+v, %v", list, err)
	}
	for _, s := range list {
		want := app.Setting{Definition: s.Definition}
		switch s.Key {
		case settings.GoogleClientID:
			want.IsSet, want.Value = true, "id"
		case settings.GoogleClientSecret:
			want.IsSet = true
		}
		if s.IsSet != want.IsSet || s.Value != want.Value {
			t.Errorf("%s = %+v, want %+v", s.Key, s, want)
		}
	}
}

func TestChangeSetting(t *testing.T) {
	f := &fakes{values: map[string]string{}}
	change := app.NewChangeSetting(f, f, f, f)
	if err := change.Execute(t.Context(), app.ChangeSettingInput{Key: settings.GoogleClientSecret, Value: "new", Origin: origin}); err != nil {
		t.Fatal(err)
	}
	if f.values[settings.GoogleClientSecret] != "new" || f.tenant != settings.SystemTenant || len(f.events) != 1 {
		t.Fatalf("state = %+v", f)
	}
	if e := f.events[0]; e.Type != "settings.setting.changed" || e.Payload != (events.SettingPayload{Key: settings.GoogleClientSecret}) || e.Origin != origin {
		t.Errorf("event = %+v", e)
	}
	for _, tt := range []struct {
		key, value string
		want       error
	}{{"nope", "x", settings.ErrUnknownKey}, {settings.PublicURL, "x", settings.ErrInvalidValue}} {
		err := change.Execute(t.Context(), app.ChangeSettingInput{Key: tt.key, Value: tt.value, Origin: origin})
		if !errors.Is(err, tt.want) || len(f.events) != 1 {
			t.Errorf("%s: error = %v, want %v", tt.key, err, tt.want)
		}
	}
}

func TestResetSetting(t *testing.T) {
	f := &fakes{values: map[string]string{settings.GoogleClientID: "id"}}
	reset := app.NewResetSetting(f, f, f, f)
	for range 2 { // the second time there is nothing to report
		if err := reset.Execute(t.Context(), app.ResetSettingInput{Key: settings.GoogleClientID, Origin: origin}); err != nil {
			t.Fatal(err)
		}
	}
	if len(f.values) != 0 || len(f.events) != 1 || f.events[0].Type != "settings.setting.reset" {
		t.Errorf("state = %+v", f)
	}
	if err := reset.Execute(t.Context(), app.ResetSettingInput{Key: "nope", Origin: origin}); !errors.Is(err, settings.ErrUnknownKey) {
		t.Errorf("error = %v", err)
	}
}
