package tui

import (
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/config"
)

// yamlPaths lists every setting of winbot.yaml, such as risk.max_contracts.
func yamlPaths(t reflect.Type, prefix string) []string {
	var out []string
	for i := range t.NumField() {
		f := t.Field(i)
		name := strings.Split(f.Tag.Get("yaml"), ",")[0]
		path := prefix + name
		switch {
		case f.Type.Kind() == reflect.Struct:
			out = append(out, yamlPaths(f.Type, path+".")...)
		case name == "strategies":
			// Written in winbot.yaml; the app chooses among them.
		case f.Type.Kind() == reflect.Map:
			for _, frame := range market.Frames {
				out = append(out, path+"."+frame.String())
			}
		default:
			out = append(out, path)
		}
	}
	return out
}

// Every setting can be changed in the app.
func TestEverySettingHasAField(t *testing.T) {
	have := map[string]bool{}
	for _, f := range fields {
		if f.path != "" {
			have[f.path] = true
		}
	}
	want := yamlPaths(reflect.TypeOf(config.Settings{}), "")
	sort.Strings(want)
	for _, p := range want {
		if !have[p] {
			t.Errorf("no field for %s", p)
		}
	}
	for _, provider := range []string{"claude", "gemini"} {
		found := false
		for _, f := range fields {
			found = found || f.key == provider
		}
		if !found {
			t.Errorf("no field for the %s API key", provider)
		}
	}
}
