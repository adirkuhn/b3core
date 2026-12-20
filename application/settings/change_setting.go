package settings

import (
	"context"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/settings"
)

// ChangeSettingInput contains the new value.
type ChangeSettingInput struct {
	Key    string
	Value  string
	Origin events.Origin
}

// ChangeSetting stores a value and records who changed it.
type ChangeSetting struct {
	transactor application.Transactor
	repository settings.Repository
	recorder   events.Recorder
	clock      application.Clock
}

// NewChangeSetting wires the use case.
func NewChangeSetting(transactor application.Transactor, repository settings.Repository, recorder events.Recorder, clock application.Clock) *ChangeSetting {
	return &ChangeSetting{transactor, repository, recorder, clock}
}

// Execute returns ErrUnknownKey or ErrInvalidValue for a bad request.
func (uc *ChangeSetting) Execute(ctx context.Context, input ChangeSettingInput) error {
	definition, err := settings.Find(input.Key)
	if err != nil {
		return err
	}
	if err := definition.Validate(input.Value); err != nil {
		return err
	}
	event, err := events.NewSettingChanged(settings.SystemTenant, definition.Key, definition.URI(), input.Origin, uc.clock.Now())
	if err != nil {
		return err
	}
	return uc.transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		if err := uc.repository.Save(ctx, definition, input.Value); err != nil {
			return err
		}
		return uc.recorder.Record(ctx, event)
	})
}
