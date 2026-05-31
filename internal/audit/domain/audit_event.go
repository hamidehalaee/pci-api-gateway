package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type Action string

const (
	ActionCreated Action = "CREATED"
	ActionUpdated Action = "UPDATED"
	ActionDeleted Action = "DELETED"
)

func (a Action) Valid() bool {
	switch a {
	case ActionCreated, ActionUpdated, ActionDeleted:
		return true
	default:
		return false
	}
}

type AuditEvent struct {
	ID             uuid.UUID      `json:"id"`
	EntityType     string         `json:"entityType"`
	EntityID       string         `json:"entityId"`
	Action         Action         `json:"action"`
	ActorID        string         `json:"actorId"`
	ActorType      string         `json:"actorType"`
	CorrelationID  string         `json:"correlationId"`
	TraceID        string         `json:"traceId,omitempty"`
	IdempotencyKey string         `json:"idempotencyKey,omitempty"`
	BeforeSnapshot map[string]any `json:"beforeSnapshot,omitempty"`
	AfterSnapshot  map[string]any `json:"afterSnapshot,omitempty"`
	ChangedFields  []string       `json:"changedFields"`
	CreatedAt      time.Time      `json:"createdAt"`
}

type QueryFilter struct {
	EntityType    string
	EntityID      string
	ActorID       string
	ActorType     string
	CorrelationID string
	TraceID       string
	Action        Action
	FromDate      *time.Time
	ToDate        *time.Time
	Limit         int
	Offset        int
}

type Repository interface {
	Create(ctx context.Context, event *AuditEvent) (*AuditEvent, error)
	GetByID(ctx context.Context, id uuid.UUID) (*AuditEvent, error)
	Query(ctx context.Context, filter QueryFilter) ([]AuditEvent, error)
}

type IdempotencyStore interface {
	GetEventID(ctx context.Context, key string) (uuid.UUID, bool, error)
	SetEventID(ctx context.Context, key string, eventID uuid.UUID, ttl time.Duration) error
}

type CorrelationStore interface {
	AddEventID(ctx context.Context, correlationID string, eventID uuid.UUID, ttl time.Duration) error
	ListEventIDs(ctx context.Context, correlationID string) ([]uuid.UUID, error)
}

type RateLimiter interface {
	Allow(ctx context.Context, actorID string) (bool, error)
}

type Publisher interface {
	Publish(ctx context.Context, event AuditEvent) error
}
