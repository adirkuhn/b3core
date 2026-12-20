package events

import (
	"time"

	"github.com/google/uuid"
)

// SettingPayload is the payload of setting events. It never contains a value.
type SettingPayload struct {
	Key string `json:"key" doc:"The setting. Its value is left out on purpose"`
}

var (
	settingChanged = define(Definition{
		Type: "settings.setting.changed", SchemaVersion: 1,
		Description: "A platform admin changed a setting.", Payload: SettingPayload{},
	})
	settingReset = define(Definition{
		Type: "settings.setting.reset", SchemaVersion: 1,
		Description: "A platform admin removed the value of a setting.", Payload: SettingPayload{},
	})
)

// NewSettingChanged reports that a setting has a new value.
func NewSettingChanged(tenantID uuid.UUID, key, uri string, origin Origin, at time.Time) (Event, error) {
	return newEvent(settingChanged, tenantID, uri, origin, at, SettingPayload{Key: key})
}

// NewSettingReset reports that a setting has no value any more.
func NewSettingReset(tenantID uuid.UUID, key, uri string, origin Origin, at time.Time) (Event, error) {
	return newEvent(settingReset, tenantID, uri, origin, at, SettingPayload{Key: key})
}
