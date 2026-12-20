// Package settings contains the use cases for the platform settings.
package settings

import (
	"context"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/settings"
)

// Setting is a declared setting and its state.
type Setting struct {
	settings.Definition
	IsSet bool
	// Value is empty for a secret, even when it is set.
	Value string
}

// ListSettings shows all settings without revealing secrets.
type ListSettings struct {
	transactor application.Transactor
	repository settings.Repository
}

// NewListSettings wires the use case.
func NewListSettings(transactor application.Transactor, repository settings.Repository) *ListSettings {
	return &ListSettings{transactor, repository}
}

// Execute runs the use case.
func (uc *ListSettings) Execute(ctx context.Context) ([]Setting, error) {
	var list []Setting
	err := uc.transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		values, err := uc.repository.All(ctx)
		if err != nil {
			return err
		}
		for _, d := range settings.Definitions() {
			value, isSet := values[d.Key]
			if d.Secret {
				value = ""
			}
			list = append(list, Setting{Definition: d, IsSet: isSet, Value: value})
		}
		return nil
	})
	return list, err
}
