package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hamilton/pci-api-gateway/internal/audit/domain"
	"github.com/hamilton/pci-api-gateway/internal/masking"
	"github.com/hamilton/pci-api-gateway/internal/validation"
)

type ServiceConfig struct {
	IdempotencyTTL      time.Duration
	CorrelationTTL      time.Duration
	RateLimitingEnabled bool
}

type Service struct {
	repo        domain.Repository
	idempotent  domain.IdempotencyStore
	correlation domain.CorrelationStore
	rateLimiter domain.RateLimiter
	publisher   domain.Publisher
	sanitizer   *masking.Sanitizer
	config      ServiceConfig
}

type Dependencies struct {
	Repository       domain.Repository
	IdempotencyStore domain.IdempotencyStore
	CorrelationStore domain.CorrelationStore
	RateLimiter      domain.RateLimiter
	Publisher        domain.Publisher
	Sanitizer        *masking.Sanitizer
	Config           ServiceConfig
}

type CreateAuditEventRequest struct {
	EntityType     string         `json:"entityType"`
	EntityID       string         `json:"entityId"`
	Action         string         `json:"action"`
	ActorID        string         `json:"actorId"`
	ActorType      string         `json:"actorType"`
	CorrelationID  string         `json:"correlationId"`
	TraceID        string         `json:"traceId,omitempty"`
	IdempotencyKey string         `json:"idempotencyKey,omitempty"`
	BeforeSnapshot map[string]any `json:"beforeSnapshot,omitempty"`
	AfterSnapshot  map[string]any `json:"afterSnapshot,omitempty"`
	ChangedFields  []string       `json:"changedFields"`
}

func NewService(deps Dependencies) *Service {
	sanitizer := deps.Sanitizer
	if sanitizer == nil {
		sanitizer = masking.NewSanitizer(nil)
	}
	return &Service{
		repo:        deps.Repository,
		idempotent:  deps.IdempotencyStore,
		correlation: deps.CorrelationStore,
		rateLimiter: deps.RateLimiter,
		publisher:   deps.Publisher,
		sanitizer:   sanitizer,
		config:      deps.Config,
	}
}

func (s *Service) CreateAuditEvent(ctx context.Context, req CreateAuditEventRequest) (*domain.AuditEvent, error) {
	if err := s.enforceRateLimit(ctx, req.ActorID); err != nil {
		return nil, err
	}

	if req.IdempotencyKey != "" && s.idempotent != nil {
		eventID, ok, err := s.idempotent.GetEventID(ctx, req.IdempotencyKey)
		if err != nil {
			return nil, err
		}
		if ok {
			existing, err := s.repo.GetByID(ctx, eventID)
			if err == nil {
				return existing, nil
			}
			if !errors.Is(err, domain.ErrAuditEventNotFound) {
				return nil, err
			}
			return nil, domain.ErrDuplicateIdempotencyKey
		}
	}

	event, err := s.prepareEvent(req)
	if err != nil {
		return nil, err
	}

	created, err := s.repo.Create(ctx, event)
	if err != nil {
		if errors.Is(err, domain.ErrDuplicateIdempotencyKey) {
			return nil, err
		}
		return nil, err
	}

	if created.IdempotencyKey != "" && s.idempotent != nil {
		if err := s.idempotent.SetEventID(ctx, created.IdempotencyKey, created.ID, s.config.IdempotencyTTL); err != nil {
			return nil, err
		}
	}

	if created.CorrelationID != "" && s.correlation != nil {
		if err := s.correlation.AddEventID(ctx, created.CorrelationID, created.ID, s.config.CorrelationTTL); err != nil {
			return nil, err
		}
	}

	return created, nil
}

func (s *Service) CreateAuditEventAsync(ctx context.Context, req CreateAuditEventRequest) (*domain.AuditEvent, error) {
	if err := s.enforceRateLimit(ctx, req.ActorID); err != nil {
		return nil, err
	}

	event, err := s.prepareEvent(req)
	if err != nil {
		return nil, err
	}
	if event.ID == uuid.Nil {
		event.ID = uuid.New()
	}

	if s.publisher == nil {
		return nil, domain.ErrMessagePublishFailed
	}
	if err := s.publisher.Publish(ctx, *event); err != nil {
		return nil, fmt.Errorf("%w: %v", domain.ErrMessagePublishFailed, err)
	}

	return event, nil
}

func (s *Service) GetAuditEventByID(ctx context.Context, id uuid.UUID) (*domain.AuditEvent, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *Service) QueryAuditEvents(ctx context.Context, filter domain.QueryFilter) ([]domain.AuditEvent, error) {
	filter.Limit = validation.ValidateLimit(filter.Limit)
	filter.Offset = validation.ValidateOffset(filter.Offset)
	return s.repo.Query(ctx, filter)
}

func (s *Service) SanitizeAuditPayload(req CreateAuditEventRequest) (CreateAuditEventRequest, error) {
	if err := s.sanitizer.ValidateNoForbidden(req.BeforeSnapshot); err != nil {
		return CreateAuditEventRequest{}, err
	}
	if err := s.sanitizer.ValidateNoForbidden(req.AfterSnapshot); err != nil {
		return CreateAuditEventRequest{}, err
	}
	if err := s.sanitizer.ValidateNoForbidden(req.ChangedFields); err != nil {
		return CreateAuditEventRequest{}, err
	}

	before, err := s.sanitizer.SanitizeMap(req.BeforeSnapshot)
	if err != nil {
		return CreateAuditEventRequest{}, err
	}
	after, err := s.sanitizer.SanitizeMap(req.AfterSnapshot)
	if err != nil {
		return CreateAuditEventRequest{}, err
	}
	changed, err := s.sanitizer.SanitizeChangedFields(req.ChangedFields)
	if err != nil {
		return CreateAuditEventRequest{}, err
	}

	req.BeforeSnapshot = before
	req.AfterSnapshot = after
	req.ChangedFields = changed
	return req, nil
}

func (s *Service) ValidateAuditPayload(req CreateAuditEventRequest) error {
	for field, value := range map[string]string{
		"entityType":    req.EntityType,
		"entityId":      req.EntityID,
		"action":        req.Action,
		"actorId":       req.ActorID,
		"actorType":     req.ActorType,
		"correlationId": req.CorrelationID,
	} {
		if err := validation.RequiredString(field, value); err != nil {
			return err
		}
	}

	action := domain.Action(strings.ToUpper(strings.TrimSpace(req.Action)))
	if err := validation.ValidateAction(action); err != nil {
		return err
	}

	if len(req.ChangedFields) == 0 {
		return fmt.Errorf("%w: changedFields is required", domain.ErrInvalidPayload)
	}

	return nil
}

func (s *Service) PublishAuditEvent(ctx context.Context, event domain.AuditEvent) error {
	if s.publisher == nil {
		return domain.ErrMessagePublishFailed
	}
	return s.publisher.Publish(ctx, event)
}

func (s *Service) ConsumeAuditEvent(ctx context.Context, body []byte) (*domain.AuditEvent, error) {
	var event domain.AuditEvent
	if err := json.Unmarshal(body, &event); err != nil {
		return nil, fmt.Errorf("%w: invalid audit message", domain.ErrInvalidPayload)
	}
	req := RequestFromEvent(event)
	return s.CreateAuditEvent(ctx, req)
}

func RequestFromEvent(event domain.AuditEvent) CreateAuditEventRequest {
	return CreateAuditEventRequest{
		EntityType:     event.EntityType,
		EntityID:       event.EntityID,
		Action:         string(event.Action),
		ActorID:        event.ActorID,
		ActorType:      event.ActorType,
		CorrelationID:  event.CorrelationID,
		TraceID:        event.TraceID,
		IdempotencyKey: event.IdempotencyKey,
		BeforeSnapshot: event.BeforeSnapshot,
		AfterSnapshot:  event.AfterSnapshot,
		ChangedFields:  event.ChangedFields,
	}
}

func (s *Service) prepareEvent(req CreateAuditEventRequest) (*domain.AuditEvent, error) {
	sanitized, err := s.SanitizeAuditPayload(req)
	if err != nil {
		return nil, err
	}
	if err := s.ValidateAuditPayload(sanitized); err != nil {
		return nil, err
	}

	return &domain.AuditEvent{
		ID:             uuid.New(),
		EntityType:     strings.TrimSpace(sanitized.EntityType),
		EntityID:       strings.TrimSpace(sanitized.EntityID),
		Action:         domain.Action(strings.ToUpper(strings.TrimSpace(sanitized.Action))),
		ActorID:        strings.TrimSpace(sanitized.ActorID),
		ActorType:      strings.TrimSpace(sanitized.ActorType),
		CorrelationID:  strings.TrimSpace(sanitized.CorrelationID),
		TraceID:        strings.TrimSpace(sanitized.TraceID),
		IdempotencyKey: strings.TrimSpace(sanitized.IdempotencyKey),
		BeforeSnapshot: sanitized.BeforeSnapshot,
		AfterSnapshot:  sanitized.AfterSnapshot,
		ChangedFields:  sanitized.ChangedFields,
		CreatedAt:      time.Now().UTC(),
	}, nil
}

func (s *Service) enforceRateLimit(ctx context.Context, actorID string) error {
	if !s.config.RateLimitingEnabled || s.rateLimiter == nil || strings.TrimSpace(actorID) == "" {
		return nil
	}
	allowed, err := s.rateLimiter.Allow(ctx, actorID)
	if err != nil {
		return err
	}
	if !allowed {
		return domain.ErrRateLimitExceeded
	}
	return nil
}
