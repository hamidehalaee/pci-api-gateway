package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hamilton/pci-api-gateway/internal/audit/domain"
	"github.com/hamilton/pci-api-gateway/internal/masking"
)

func TestCreateAuditEventRejectsCVV(t *testing.T) {
	service := newTestService()
	req := safeRequest()
	req.BeforeSnapshot = map[string]any{"cvv": "123"}

	_, err := service.CreateAuditEvent(context.Background(), req)
	if !errors.Is(err, domain.ErrCVVDetected) {
		t.Fatalf("expected ErrCVVDetected, got %v", err)
	}
}

func TestCreateAuditEventRejectsCVC(t *testing.T) {
	service := newTestService()
	req := safeRequest()
	req.BeforeSnapshot = map[string]any{"cvc": "123"}

	_, err := service.CreateAuditEvent(context.Background(), req)
	if !errors.Is(err, domain.ErrCVVDetected) {
		t.Fatalf("expected ErrCVVDetected, got %v", err)
	}
}

func TestCreateAuditEventRejectsUnsafePAN(t *testing.T) {
	service := newTestService()
	req := safeRequest()
	req.BeforeSnapshot = map[string]any{"cardNumber": "4111111111111111"}

	_, err := service.CreateAuditEvent(context.Background(), req)
	if !errors.Is(err, domain.ErrUnsafePANDetected) {
		t.Fatalf("expected ErrUnsafePANDetected, got %v", err)
	}
}

func TestCreateAuditEventAcceptsMaskedCardNumber(t *testing.T) {
	service := newTestService()
	req := safeRequest()
	req.BeforeSnapshot = map[string]any{"maskedCardNumber": "************1111"}

	event, err := service.CreateAuditEvent(context.Background(), req)
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	if event.BeforeSnapshot["maskedCardNumber"] != "************1111" {
		t.Fatalf("expected masked card number to be stored")
	}
}

func TestCreateAuditEventAcceptsTokenizedPaymentMethod(t *testing.T) {
	service := newTestService()
	req := safeRequest()
	req.BeforeSnapshot = map[string]any{"paymentMethodToken": "pm_tok_123"}

	event, err := service.CreateAuditEvent(context.Background(), req)
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	if event.BeforeSnapshot["paymentMethodToken"] != "pm_tok_123" {
		t.Fatalf("expected payment method token to be preserved")
	}
}

func newTestService() *Service {
	return NewService(Dependencies{
		Repository:       newMemoryRepo(),
		IdempotencyStore: newMemoryState(),
		CorrelationStore: newMemoryState(),
		Sanitizer:        masking.NewSanitizer(nil),
		Config: ServiceConfig{
			IdempotencyTTL: 24 * time.Hour,
			CorrelationTTL: 24 * time.Hour,
		},
	})
}

func safeRequest() CreateAuditEventRequest {
	return CreateAuditEventRequest{
		EntityType:     "PaymentMethod",
		EntityID:       "pm_123",
		Action:         "UPDATED",
		ActorID:        "user_123",
		ActorType:      "MERCHANT_ADMIN",
		CorrelationID:  "corr_123",
		TraceID:        "trace_123",
		IdempotencyKey: uuid.NewString(),
		BeforeSnapshot: map[string]any{"status": "ACTIVE"},
		AfterSnapshot:  map[string]any{"status": "DISABLED"},
		ChangedFields:  []string{"status"},
	}
}

type memoryRepo struct {
	events map[uuid.UUID]domain.AuditEvent
}

func newMemoryRepo() *memoryRepo {
	return &memoryRepo{events: map[uuid.UUID]domain.AuditEvent{}}
}

func (r *memoryRepo) Create(_ context.Context, event *domain.AuditEvent) (*domain.AuditEvent, error) {
	if event.ID == uuid.Nil {
		event.ID = uuid.New()
	}
	if event.CreatedAt.IsZero() {
		event.CreatedAt = time.Now().UTC()
	}
	r.events[event.ID] = *event
	created := r.events[event.ID]
	return &created, nil
}

func (r *memoryRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.AuditEvent, error) {
	event, ok := r.events[id]
	if !ok {
		return nil, domain.ErrAuditEventNotFound
	}
	return &event, nil
}

func (r *memoryRepo) Query(_ context.Context, filter domain.QueryFilter) ([]domain.AuditEvent, error) {
	var out []domain.AuditEvent
	for _, event := range r.events {
		if filter.EntityType != "" && event.EntityType != filter.EntityType {
			continue
		}
		if filter.EntityID != "" && event.EntityID != filter.EntityID {
			continue
		}
		if filter.ActorID != "" && event.ActorID != filter.ActorID {
			continue
		}
		if filter.ActorType != "" && event.ActorType != filter.ActorType {
			continue
		}
		if filter.CorrelationID != "" && event.CorrelationID != filter.CorrelationID {
			continue
		}
		out = append(out, event)
	}
	return out, nil
}

type memoryState struct {
	idempotency map[string]uuid.UUID
	correlation map[string][]uuid.UUID
}

func newMemoryState() *memoryState {
	return &memoryState{
		idempotency: map[string]uuid.UUID{},
		correlation: map[string][]uuid.UUID{},
	}
}

func (s *memoryState) GetEventID(_ context.Context, key string) (uuid.UUID, bool, error) {
	id, ok := s.idempotency[key]
	return id, ok, nil
}

func (s *memoryState) SetEventID(_ context.Context, key string, eventID uuid.UUID, _ time.Duration) error {
	s.idempotency[key] = eventID
	return nil
}

func (s *memoryState) AddEventID(_ context.Context, correlationID string, eventID uuid.UUID, _ time.Duration) error {
	s.correlation[correlationID] = append([]uuid.UUID{eventID}, s.correlation[correlationID]...)
	return nil
}

func (s *memoryState) ListEventIDs(_ context.Context, correlationID string) ([]uuid.UUID, error) {
	return s.correlation[correlationID], nil
}
