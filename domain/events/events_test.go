package events_test

import (
	"errors"
	"reflect"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/events"
)

func TestNewTenantCreated(t *testing.T) {
	tenantID := uuid.New()
	origin := events.Origin{ActorURI: "urn:b3lab:system", CorrelationID: uuid.New()}
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	got, err := events.NewTenantCreated(tenantID, origin, at)
	if err != nil {
		t.Fatalf("error = %v", err)
	}
	if got.ID.Version() != 7 {
		t.Errorf("event ID version = %d, want 7", got.ID.Version())
	}
	want := events.Event{
		ID:            got.ID,
		TenantID:      tenantID,
		Type:          "tenancy.tenant.created",
		SchemaVersion: 1,
		EntityURI:     "urn:b3lab:tenant:" + tenantID.String(),
		Origin:        origin,
		OccurredAt:    at,
		Payload:       events.TenantCreatedPayload{TenantID: tenantID},
	}
	if got != want {
		t.Errorf("event = %+v, want %+v", got, want)
	}
	if want := "urn:b3lab:event:" + got.ID.String(); got.URI() != want {
		t.Errorf("URI() = %q, want %q", got.URI(), want)
	}
}

func TestEventNeedsAnOrigin(t *testing.T) {
	for name, origin := range map[string]events.Origin{
		"no actor":       {CorrelationID: uuid.New()},
		"foreign actor":  {ActorURI: "someone", CorrelationID: uuid.New()},
		"no correlation": {ActorURI: "urn:b3lab:system"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := events.NewTenantCreated(uuid.New(), origin, time.Now())
			if !errors.Is(err, events.ErrInvalidOrigin) {
				t.Errorf("error = %v, want ErrInvalidOrigin", err)
			}
		})
	}
}

func TestCatalogIsWellFormed(t *testing.T) {
	catalog := events.Catalog()
	if len(catalog) == 0 {
		t.Fatal("catalog is empty")
	}
	var types []string
	name := regexp.MustCompile(`^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$`)
	for _, def := range catalog {
		types = append(types, def.Type)
		if !name.MatchString(def.Type) {
			t.Errorf("%q does not follow {domain}.{entity}.{verb}", def.Type)
		}
		if def.SchemaVersion < 1 || def.Description == "" {
			t.Errorf("%s needs a schema version and a description", def.Type)
		}
		payload := reflect.TypeOf(def.Payload)
		if payload == nil || payload.Kind() != reflect.Struct {
			t.Errorf("%s payload is not a struct", def.Type)
			continue
		}
		for field := range payload.Fields() {
			if field.Tag.Get("json") == "" || field.Tag.Get("doc") == "" {
				t.Errorf("%s.%s needs json and doc tags", payload.Name(), field.Name)
			}
		}
	}
	if !slices.IsSorted(types) || len(slices.Compact(slices.Clone(types))) != len(types) {
		t.Errorf("types are not sorted and unique: %v", types)
	}
}
