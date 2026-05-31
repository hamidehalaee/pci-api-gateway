package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hamilton/pci-api-gateway/internal/audit/domain"
	"github.com/hamilton/pci-api-gateway/internal/validation"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type Repository struct {
	db *gorm.DB
}

type AuditEventModel struct {
	ID             uuid.UUID      `gorm:"type:uuid;primaryKey;column:id"`
	EntityType     string         `gorm:"type:varchar(128);not null;column:entity_type;index:idx_audit_entity,priority:1"`
	EntityID       string         `gorm:"type:varchar(256);not null;column:entity_id;index:idx_audit_entity,priority:2"`
	Action         string         `gorm:"type:varchar(32);not null;column:action;index"`
	ActorID        string         `gorm:"type:varchar(256);not null;column:actor_id;index"`
	ActorType      string         `gorm:"type:varchar(128);not null;column:actor_type"`
	CorrelationID  string         `gorm:"type:varchar(256);not null;column:correlation_id;index"`
	TraceID        *string        `gorm:"type:varchar(256);column:trace_id;index"`
	IdempotencyKey *string        `gorm:"type:varchar(256);column:idempotency_key"`
	BeforeSnapshot datatypes.JSON `gorm:"type:jsonb;column:before_snapshot"`
	AfterSnapshot  datatypes.JSON `gorm:"type:jsonb;column:after_snapshot"`
	ChangedFields  datatypes.JSON `gorm:"type:jsonb;not null;column:changed_fields"`
	CreatedAt      time.Time      `gorm:"type:timestamptz;not null;column:created_at;index"`
}

func (AuditEventModel) TableName() string {
	return "audit_events"
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Create(ctx context.Context, event *domain.AuditEvent) (*domain.AuditEvent, error) {
	model, err := toModel(event)
	if err != nil {
		return nil, err
	}
	if model.ID == uuid.Nil {
		model.ID = uuid.New()
	}
	if model.CreatedAt.IsZero() {
		model.CreatedAt = time.Now().UTC()
	}

	if err := r.db.WithContext(ctx).Create(model).Error; err != nil {
		if isDuplicateIdempotencyError(err) {
			return nil, domain.ErrDuplicateIdempotencyKey
		}
		return nil, err
	}

	return toDomain(model)
}

func (r *Repository) GetByID(ctx context.Context, id uuid.UUID) (*domain.AuditEvent, error) {
	var model AuditEventModel
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&model).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrAuditEventNotFound
	}
	if err != nil {
		return nil, err
	}
	return toDomain(&model)
}

func (r *Repository) Query(ctx context.Context, filter domain.QueryFilter) ([]domain.AuditEvent, error) {
	query := r.db.WithContext(ctx).Model(&AuditEventModel{})

	if filter.EntityType != "" {
		query = query.Where("entity_type = ?", filter.EntityType)
	}
	if filter.EntityID != "" {
		query = query.Where("entity_id = ?", filter.EntityID)
	}
	if filter.ActorID != "" {
		query = query.Where("actor_id = ?", filter.ActorID)
	}
	if filter.ActorType != "" {
		query = query.Where("actor_type = ?", filter.ActorType)
	}
	if filter.CorrelationID != "" {
		query = query.Where("correlation_id = ?", filter.CorrelationID)
	}
	if filter.TraceID != "" {
		query = query.Where("trace_id = ?", filter.TraceID)
	}
	if filter.Action != "" {
		query = query.Where("action = ?", filter.Action)
	}
	if filter.FromDate != nil {
		query = query.Where("created_at >= ?", *filter.FromDate)
	}
	if filter.ToDate != nil {
		query = query.Where("created_at <= ?", *filter.ToDate)
	}

	limit := validation.ValidateLimit(filter.Limit)
	offset := validation.ValidateOffset(filter.Offset)

	var models []AuditEventModel
	if err := query.Order("created_at DESC").Limit(limit).Offset(offset).Find(&models).Error; err != nil {
		return nil, err
	}

	events := make([]domain.AuditEvent, 0, len(models))
	for i := range models {
		event, err := toDomain(&models[i])
		if err != nil {
			return nil, err
		}
		events = append(events, *event)
	}
	return events, nil
}

func toModel(event *domain.AuditEvent) (*AuditEventModel, error) {
	before, err := marshalNullableJSON(event.BeforeSnapshot)
	if err != nil {
		return nil, err
	}
	after, err := marshalNullableJSON(event.AfterSnapshot)
	if err != nil {
		return nil, err
	}
	changed, err := json.Marshal(event.ChangedFields)
	if err != nil {
		return nil, err
	}
	if len(changed) == 0 || string(changed) == "null" {
		changed = []byte("[]")
	}

	return &AuditEventModel{
		ID:             event.ID,
		EntityType:     event.EntityType,
		EntityID:       event.EntityID,
		Action:         string(event.Action),
		ActorID:        event.ActorID,
		ActorType:      event.ActorType,
		CorrelationID:  event.CorrelationID,
		TraceID:        stringPtrOrNil(event.TraceID),
		IdempotencyKey: stringPtrOrNil(event.IdempotencyKey),
		BeforeSnapshot: before,
		AfterSnapshot:  after,
		ChangedFields:  datatypes.JSON(changed),
		CreatedAt:      event.CreatedAt,
	}, nil
}

func toDomain(model *AuditEventModel) (*domain.AuditEvent, error) {
	before, err := unmarshalNullableMap(model.BeforeSnapshot)
	if err != nil {
		return nil, err
	}
	after, err := unmarshalNullableMap(model.AfterSnapshot)
	if err != nil {
		return nil, err
	}
	var changed []string
	if len(model.ChangedFields) > 0 {
		if err := json.Unmarshal(model.ChangedFields, &changed); err != nil {
			return nil, err
		}
	}
	if changed == nil {
		changed = []string{}
	}

	return &domain.AuditEvent{
		ID:             model.ID,
		EntityType:     model.EntityType,
		EntityID:       model.EntityID,
		Action:         domain.Action(model.Action),
		ActorID:        model.ActorID,
		ActorType:      model.ActorType,
		CorrelationID:  model.CorrelationID,
		TraceID:        derefString(model.TraceID),
		IdempotencyKey: derefString(model.IdempotencyKey),
		BeforeSnapshot: before,
		AfterSnapshot:  after,
		ChangedFields:  changed,
		CreatedAt:      model.CreatedAt,
	}, nil
}

func marshalNullableJSON(value map[string]any) (datatypes.JSON, error) {
	if value == nil {
		return nil, nil
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return datatypes.JSON(raw), nil
}

func unmarshalNullableMap(raw datatypes.JSON) (map[string]any, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func stringPtrOrNil(value string) *string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return &value
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func isDuplicateIdempotencyError(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "duplicate") && strings.Contains(msg, "idempotency")
}
