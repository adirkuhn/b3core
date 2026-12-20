package eventwire_test

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/internal/eventwire"
)

func TestDecode(t *testing.T) {
	want := eventwire.Envelope{EventID: uuid.New(), TenantID: uuid.New(), Type: "a.b.c"}
	data, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := eventwire.Decode(data)
	if err != nil || got.EventID != want.EventID || got.TenantID != want.TenantID || got.Type != want.Type {
		t.Errorf("Decode() = %+v, %v", got, err)
	}
}

func TestDecodeRejectsUnusableMessages(t *testing.T) {
	id := uuid.NewString()
	for name, data := range map[string]string{
		"not JSON":  "x",
		"no event":  `{"tenant_id":"` + id + `","type":"a.b.c"}`,
		"no tenant": `{"event_id":"` + id + `","type":"a.b.c"}`,
		"no type":   `{"event_id":"` + id + `","tenant_id":"` + id + `"}`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := eventwire.Decode([]byte(data)); err == nil {
				t.Error("Decode() error = nil")
			}
		})
	}
}
