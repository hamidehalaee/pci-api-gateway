package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	stdhttp "net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hamilton/pci-api-gateway/internal/audit/application"
	"github.com/hamilton/pci-api-gateway/internal/audit/domain"
	audithttp "github.com/hamilton/pci-api-gateway/internal/audit/transport/http"
	"github.com/hamilton/pci-api-gateway/internal/masking"
)

func TestPostAuditEventsSuccess(t *testing.T) {
	router := newTestRouter()
	body := mustJSON(t, safeHTTPPayload("user_123", "corr_123"))

	response := httptest.NewRecorder()
	request := httptest.NewRequest(stdhttp.MethodPost, "/audit-events", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(response, request)

	if response.Code != stdhttp.StatusCreated {
		t.Fatalf("expected 201, got %d body=%s", response.Code, response.Body.String())
	}
	var event domain.AuditEvent
	if err := json.Unmarshal(response.Body.Bytes(), &event); err != nil {
		t.Fatalf("decode response failed: %v", err)
	}
	if event.ID == uuid.Nil {
		t.Fatalf("expected event ID")
	}
}

func TestPostAuditEventsRejectsCVV(t *testing.T) {
	router := newTestRouter()
	payload := safeHTTPPayload("user_123", "corr_123")
	payload["beforeSnapshot"] = map[string]any{"cvv": "123"}

	response := postJSON(t, router, "/audit-events", payload)
	if response.Code != stdhttp.StatusBadRequest {
		t.Fatalf("expected 400, got %d body=%s", response.Code, response.Body.String())
	}
}

func TestPostAuditEventsRejectsUnsafePAN(t *testing.T) {
	router := newTestRouter()
	payload := safeHTTPPayload("user_123", "corr_123")
	payload["beforeSnapshot"] = map[string]any{"cardNumber": "4111111111111111"}

	response := postJSON(t, router, "/audit-events", payload)
	if response.Code != stdhttp.StatusBadRequest {
		t.Fatalf("expected 400, got %d body=%s", response.Code, response.Body.String())
	}
}

func TestGetAuditEventByIDSuccess(t *testing.T) {
	router := newTestRouter()
	createResponse := postJSON(t, router, "/audit-events", safeHTTPPayload("user_123", "corr_123"))
	if createResponse.Code != stdhttp.StatusCreated {
		t.Fatalf("create expected 201, got %d", createResponse.Code)
	}
	var created domain.AuditEvent
	if err := json.Unmarshal(createResponse.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create response failed: %v", err)
	}

	response := httptest.NewRecorder()
	request := httptest.NewRequest(stdhttp.MethodGet, "/audit-events/"+created.ID.String(), nil)
	router.ServeHTTP(response, request)

	if response.Code != stdhttp.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", response.Code, response.Body.String())
	}
}

func TestGetAuditEventsFiltersCorrectly(t *testing.T) {
	router := newTestRouter()
	postJSON(t, router, "/audit-events", safeHTTPPayload("user_1", "corr_1"))
	postJSON(t, router, "/audit-events", safeHTTPPayload("user_2", "corr_2"))

	response := httptest.NewRecorder()
	request := httptest.NewRequest(stdhttp.MethodGet, "/audit-events?entityType=PaymentMethod&actorId=user_1", nil)
	router.ServeHTTP(response, request)

	if response.Code != stdhttp.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", response.Code, response.Body.String())
	}
	var payload struct {
		Data []domain.AuditEvent `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode query response failed: %v", err)
	}
	if len(payload.Data) != 1 {
		t.Fatalf("expected one filtered event, got %d", len(payload.Data))
	}
	if payload.Data[0].ActorID != "user_1" {
		t.Fatalf("expected actor user_1, got %s", payload.Data[0].ActorID)
	}
}

func newTestRouter() stdhttp.Handler {
	service := application.NewService(application.Dependencies{
		Repository: newHTTPMemoryRepo(),
		Sanitizer:  masking.NewSanitizer(nil),
	})
	return audithttp.NewRouter(service, audithttp.ReadinessFunc(func(context.Context) map[string]error {
		return map[string]error{
			"postgres": nil,
			"redis":    nil,
			"rabbitmq": nil,
		}
	}))
}

func safeHTTPPayload(actorID, correlationID string) map[string]any {
	return map[string]any{
		"entityType":     "PaymentMethod",
		"entityId":       "pm_123",
		"action":         "UPDATED",
		"actorId":        actorID,
		"actorType":      "MERCHANT_ADMIN",
		"correlationId":  correlationID,
		"traceId":        "trace_123",
		"idempotencyKey": uuid.NewString(),
		"beforeSnapshot": map[string]any{"maskedCardNumber": "************1111", "status": "ACTIVE"},
		"afterSnapshot":  map[string]any{"maskedCardNumber": "************1111", "status": "DISABLED"},
		"changedFields":  []string{"status"},
	}
}

func postJSON(t *testing.T, router stdhttp.Handler, path string, payload map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	body := mustJSON(t, payload)
	response := httptest.NewRecorder()
	request := httptest.NewRequest(stdhttp.MethodPost, path, bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(response, request)
	return response
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	body, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("json marshal failed: %v", err)
	}
	return body
}

type httpMemoryRepo struct {
	events map[uuid.UUID]domain.AuditEvent
}

func newHTTPMemoryRepo() *httpMemoryRepo {
	return &httpMemoryRepo{events: map[uuid.UUID]domain.AuditEvent{}}
}

func (r *httpMemoryRepo) Create(_ context.Context, event *domain.AuditEvent) (*domain.AuditEvent, error) {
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

func (r *httpMemoryRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.AuditEvent, error) {
	event, ok := r.events[id]
	if !ok {
		return nil, domain.ErrAuditEventNotFound
	}
	return &event, nil
}

func (r *httpMemoryRepo) Query(_ context.Context, filter domain.QueryFilter) ([]domain.AuditEvent, error) {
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
		if filter.TraceID != "" && event.TraceID != filter.TraceID {
			continue
		}
		if filter.Action != "" && event.Action != filter.Action {
			continue
		}
		out = append(out, event)
	}
	return out, nil
}
