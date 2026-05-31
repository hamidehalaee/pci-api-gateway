package rabbitmq

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hamilton/pci-api-gateway/internal/audit/domain"
	"github.com/hamilton/pci-api-gateway/internal/messaging"
	amqp "github.com/rabbitmq/amqp091-go"
)

func TestPublishesAuditEvent(t *testing.T) {
	channel := &fakePublishChannel{confirm: make(chan amqp.Confirmation, 1)}
	publisher := NewPublisherForChannel(channel, true)

	event := domain.AuditEvent{
		ID:            uuid.New(),
		EntityType:    "PaymentMethod",
		EntityID:      "pm_123",
		Action:        domain.ActionUpdated,
		ActorID:       "user_123",
		ActorType:     "MERCHANT_ADMIN",
		CorrelationID: "corr_123",
		ChangedFields: []string{"status"},
		CreatedAt:     time.Now().UTC(),
	}

	if err := publisher.Publish(context.Background(), event); err != nil {
		t.Fatalf("publish failed: %v", err)
	}
	if channel.exchange != messaging.AuditExchange {
		t.Fatalf("unexpected exchange: %s", channel.exchange)
	}
	if channel.routingKey != messaging.AuditRoutingKey {
		t.Fatalf("unexpected routing key: %s", channel.routingKey)
	}
	if channel.publishing.DeliveryMode != amqp.Persistent {
		t.Fatalf("expected persistent message")
	}
	decoded, err := DecodeEvent(channel.publishing.Body)
	if err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if decoded.ID != event.ID {
		t.Fatalf("expected event ID %s, got %s", event.ID, decoded.ID)
	}
}

func TestConsumesAuditEventPayload(t *testing.T) {
	event := domain.AuditEvent{
		ID:            uuid.New(),
		EntityType:    "PaymentMethod",
		EntityID:      "pm_123",
		Action:        domain.ActionUpdated,
		ActorID:       "user_123",
		ActorType:     "MERCHANT_ADMIN",
		CorrelationID: "corr_123",
		ChangedFields: []string{"status"},
	}
	body, err := EncodeEvent(event)
	if err != nil {
		t.Fatalf("encode failed: %v", err)
	}
	decoded, err := DecodeEvent(body)
	if err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if decoded.EntityID != event.EntityID {
		t.Fatalf("expected entity ID %s, got %s", event.EntityID, decoded.EntityID)
	}
}

func TestHandlesInvalidMessage(t *testing.T) {
	if _, err := DecodeEvent([]byte("{invalid json")); err == nil {
		t.Fatalf("expected invalid message error")
	}
}

func TestRoutesFailedMessageToDLQAfterMaxRetries(t *testing.T) {
	headers := amqp.Table{messaging.RetryCountHeader: int32(3)}
	if !ShouldDeadLetter(headers, 3) {
		t.Fatalf("expected message to be routed to DLQ")
	}
}

type fakePublishChannel struct {
	exchange   string
	routingKey string
	publishing amqp.Publishing
	confirm    chan amqp.Confirmation
}

func (f *fakePublishChannel) PublishWithContext(_ context.Context, exchange, key string, _ bool, _ bool, msg amqp.Publishing) error {
	f.exchange = exchange
	f.routingKey = key
	f.publishing = msg
	if f.confirm != nil {
		f.confirm <- amqp.Confirmation{Ack: true}
	}
	return nil
}

func (f *fakePublishChannel) NotifyPublish(confirm chan amqp.Confirmation) chan amqp.Confirmation {
	f.confirm = confirm
	return confirm
}

func (f *fakePublishChannel) Confirm(bool) error {
	return nil
}

func (f *fakePublishChannel) Close() error {
	return nil
}
