// Package tenancy contains the use cases for tenants.
package tenancy

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/tenancy"
)

// CreateTenantInput is the request to create a tenant.
type CreateTenantInput struct {
	// ID is optional. A caller sets it to create the tenant inside its own
	// transaction for that tenant.
	ID     uuid.UUID
	Name   string
	Origin events.Origin
}

// CreateTenantOutput identifies the created tenant.
type CreateTenantOutput struct {
	ID  uuid.UUID
	URI string
}

// CreateTenant creates a tenant and records tenancy.tenant.created.
type CreateTenant struct {
	transactor application.Transactor
	tenants    tenancy.Repository
	recorder   events.Recorder
	clock      application.Clock
}

// NewCreateTenant wires the use case.
func NewCreateTenant(
	transactor application.Transactor,
	tenants tenancy.Repository,
	recorder events.Recorder,
	clock application.Clock,
) *CreateTenant {
	return &CreateTenant{transactor: transactor, tenants: tenants, recorder: recorder, clock: clock}
}

// Execute runs the use case.
func (uc *CreateTenant) Execute(ctx context.Context, input CreateTenantInput) (CreateTenantOutput, error) {
	now := uc.clock.Now()
	tenant, err := tenancy.NewTenant(input.Name, now)
	if err != nil {
		return CreateTenantOutput{}, err
	}
	if input.ID != uuid.Nil {
		tenant.ID = input.ID
	}
	event, err := events.NewTenantCreated(tenant.ID, input.Origin, now)
	if err != nil {
		return CreateTenantOutput{}, err
	}
	err = uc.transactor.WithTenant(ctx, tenant.ID, func(ctx context.Context) error {
		if err := uc.tenants.Create(ctx, tenant); err != nil {
			return err
		}
		return uc.recorder.Record(ctx, event)
	})
	if err != nil {
		return CreateTenantOutput{}, fmt.Errorf("create tenant: %w", err)
	}
	return CreateTenantOutput{ID: tenant.ID, URI: tenant.URI()}, nil
}
