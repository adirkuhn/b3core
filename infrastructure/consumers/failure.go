package consumers

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/adirkuhn/b3core/infrastructure/messaging"
	"github.com/adirkuhn/b3core/internal/eventwire"
)

const maxReasonLength = 1000

// failure is the message of a delivery that will not be repeated.
type failure struct {
	ID       uuid.UUID `json:"id"`
	Consumer string    `json:"consumer"`
	EventID  uuid.UUID `json:"event_id"`
	TenantID uuid.UUID `json:"tenant_id"`
	Attempts int       `json:"attempts"`
	Reason   string    `json:"reason"`
}

// newFailure derives the ID from the failed delivery, so that reporting the
// same failure twice leads to one dead letter.
func newFailure(consumer string, event eventwire.Envelope, sequence uint64, attempts int, reason string) failure {
	key := fmt.Sprintf("%s:%s:%d", consumer, event.EventID, sequence)
	return failure{
		ID:       uuid.NewSHA1(uuid.NameSpaceOID, []byte(key)),
		Consumer: consumer,
		EventID:  event.EventID,
		TenantID: event.TenantID,
		Attempts: attempts,
		Reason:   cleanReason(reason),
	}
}

// cleanReason removes what PostgreSQL cannot store and limits the length.
func cleanReason(reason string) string {
	reason = strings.ReplaceAll(strings.ToValidUTF8(reason, "?"), "\x00", "?")
	if runes := []rune(reason); len(runes) > maxReasonLength {
		return string(runes[:maxReasonLength])
	}
	return reason
}

func publishFailure(ctx context.Context, js jetstream.JetStream, f failure) error {
	data, err := json.Marshal(f)
	if err != nil {
		return err
	}
	_, err = js.PublishMsg(ctx, &nats.Msg{Subject: messaging.DeadLetterSubjectPrefix + f.Consumer, Data: data},
		jetstream.WithMsgID(f.ID.String()))
	return err
}
