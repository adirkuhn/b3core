package settings_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/adirkuhn/b3core/domain/settings"
)

func TestDefinitions(t *testing.T) {
	var keys []string
	for _, d := range settings.Definitions() {
		keys = append(keys, d.Key)
		if d.Description == "" || d.URI() != "urn:b3lab:setting:"+d.Key {
			t.Errorf("%+v, URI = %s", d, d.URI())
		}
	}
	if !slices.IsSorted(keys) || len(slices.Compact(keys)) != len(keys) {
		t.Errorf("keys are not sorted and unique: %v", keys)
	}
	if _, err := settings.Find("nope"); !errors.Is(err, settings.ErrUnknownKey) {
		t.Errorf("Find() error = %v", err)
	}
	if d, err := settings.Find(settings.GoogleClientSecret); err != nil || !d.Secret {
		t.Errorf("client secret: %+v, %v", d, err)
	}
}

func TestValidate(t *testing.T) {
	for key, values := range map[string]map[string]bool{
		settings.GoogleClientID: {"id": true, "": false, " id": false, "a\nb": false, strings.Repeat("x", 2001): false},
		settings.PublicURL: {"https://b3.example.com": true, "https://b3.example.com:8443": true, "http://b3.example.com": false,
			"https://b3.example.com/": false, "https://b3.example.com/x": false, "https://u:p@b3.example.com": false,
			"https://": false, "javascript:alert(1)": false},
	} {
		d, err := settings.Find(key)
		if err != nil {
			t.Fatal(err)
		}
		for value, valid := range values {
			if err := d.Validate(value); (err == nil) != valid || err != nil && !errors.Is(err, settings.ErrInvalidValue) {
				t.Errorf("%s = %q: error = %v, want valid = %v", key, value, err, valid)
			}
		}
	}
}
