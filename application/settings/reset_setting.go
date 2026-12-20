package settings

import (
	"context"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/settings"
)

// ResetSettingInput names the setting.
type ResetSettingInput struct {
	Key    string
	Origin events.Origin
}

// ResetSetting removes a value.
type ResetSetting struct {
	transactor application.Transactor
	repository settings.Repository
	recorder   events.Recorder
	clock      application.Clock
}

// NewResetSetting wires the use case.
func NewResetSetting(transactor application.Transactor, repository settings.Repository, recorder events.Recorder, clock application.Clock) *ResetSetting {
	return &ResetSetting{transactor, repository, recorder, clock}
}

// Execute succeeds without an event when the setting has no value.
func (uc *ResetSetting) Execute(ctx context.Context, input ResetSettingInput) error {
	definition, err := settings.Find(input.Key)
	if err != nil {
		return err
	}
	event, err := events.NewSettingReset(settings.SystemTenant, definition.Key, definition.URI(), input.Origin, uc.clock.Now())
	if err != nil {
		return err
	}
	return uc.transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		existed, err := uc.repository.Delete(ctx, definition.Key)
		if err != nil || !existed {
			return err
		}
		return uc.recorder.Record(ctx, event)
	})
}
