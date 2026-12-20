package events

import (
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/urn"
)

// TenantCreatedPayload is the payload of tenancy.tenant.created.
type TenantCreatedPayload struct {
	TenantID uuid.UUID `json:"tenant_id" doc:"The new tenant"`
}

var tenantCreated = define(Definition{
	Type:          "tenancy.tenant.created",
	SchemaVersion: 1,
	Description:   "A tenant was created.",
	Payload:       TenantCreatedPayload{},
})

// NewTenantCreated reports that a tenant was created.
func NewTenantCreated(tenantID uuid.UUID, origin Origin, at time.Time) (Event, error) {
	return newEvent(tenantCreated, tenantID, urn.New("tenant", tenantID), origin, at,
		TenantCreatedPayload{TenantID: tenantID})
}
