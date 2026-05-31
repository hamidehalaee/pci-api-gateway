package postgres

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hamilton/pci-api-gateway/internal/audit/domain"
	gormpostgres "gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestRepositoryCreatesAndQueriesAuditEvents(t *testing.T) {
	dsn := os.Getenv("POSTGRES_TEST_DSN")
	if dsn == "" {
		t.Skip("set POSTGRES_TEST_DSN to run PostgreSQL repository integration tests")
	}

	db, err := gorm.Open(gormpostgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open postgres failed: %v", err)
	}
	if err := db.AutoMigrate(&AuditEventModel{}); err != nil {
		t.Fatalf("automigrate failed: %v", err)
	}

	repo := NewRepository(db)
	event := &domain.AuditEvent{
		ID:            uuid.New(),
		EntityType:    "PaymentMethod",
		EntityID:      "pm_repo",
		Action:        domain.ActionUpdated,
		ActorID:       "user_repo",
		ActorType:     "MERCHANT_ADMIN",
		CorrelationID: "corr_repo",
		BeforeSnapshot: map[string]any{
			"status": "ACTIVE",
		},
		AfterSnapshot: map[string]any{
			"status": "DISABLED",
		},
		ChangedFields: []string{"status"},
		CreatedAt:     time.Now().UTC(),
	}

	created, err := repo.Create(context.Background(), event)
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	if created.ID != event.ID {
		t.Fatalf("expected created ID %s, got %s", event.ID, created.ID)
	}

	byEntity, err := repo.Query(context.Background(), domain.QueryFilter{EntityType: "PaymentMethod", EntityID: "pm_repo"})
	if err != nil {
		t.Fatalf("query by entity failed: %v", err)
	}
	if len(byEntity) == 0 {
		t.Fatalf("expected query by entity to return event")
	}

	byActor, err := repo.Query(context.Background(), domain.QueryFilter{ActorID: "user_repo"})
	if err != nil {
		t.Fatalf("query by actor failed: %v", err)
	}
	if len(byActor) == 0 {
		t.Fatalf("expected query by actor to return event")
	}

	byCorrelation, err := repo.Query(context.Background(), domain.QueryFilter{CorrelationID: "corr_repo"})
	if err != nil {
		t.Fatalf("query by correlation failed: %v", err)
	}
	if len(byCorrelation) == 0 {
		t.Fatalf("expected query by correlation to return event")
	}
}
