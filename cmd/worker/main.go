package main

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"syscall"

	"github.com/hamilton/pci-api-gateway/internal/audit/application"
	"github.com/hamilton/pci-api-gateway/internal/audit/infrastructure/postgres"
	"github.com/hamilton/pci-api-gateway/internal/audit/infrastructure/rabbitmq"
	infraredis "github.com/hamilton/pci-api-gateway/internal/audit/infrastructure/redis"
	"github.com/hamilton/pci-api-gateway/internal/config"
	"github.com/hamilton/pci-api-gateway/internal/database"
	"github.com/hamilton/pci-api-gateway/internal/logger"
	"github.com/hamilton/pci-api-gateway/internal/masking"
)

func main() {
	cfg := config.Load()
	log := logger.New(cfg.AppEnv)
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	db, err := database.ConnectPostgres(ctx, cfg.Postgres)
	if err != nil {
		log.Error("postgres connection failed", "error", err)
		os.Exit(1)
	}

	redisClient := infraredis.NewClient(cfg.Redis)
	redisStore := infraredis.NewStore(redisClient, infraredis.StoreConfig{
		RateLimitEnabled:       false,
		RateLimitMaxRequests:   cfg.Audit.RateLimitMaxRequests,
		RateLimitWindowSeconds: cfg.Audit.RateLimitWindowSeconds,
	})
	defer redisStore.Close()

	service := application.NewService(application.Dependencies{
		Repository:       postgres.NewRepository(db),
		IdempotencyStore: redisStore,
		CorrelationStore: redisStore,
		Sanitizer:        masking.NewSanitizer(cfg.Audit.SensitiveFieldNames),
		Config: application.ServiceConfig{
			IdempotencyTTL:      cfg.Audit.IdempotencyTTL,
			CorrelationTTL:      cfg.Audit.CorrelationTTL,
			RateLimitingEnabled: false,
		},
	})

	consumer, err := rabbitmq.DialConsumer(cfg.RabbitMQ.URL, log, func(ctx context.Context, body []byte) error {
		_, err := service.ConsumeAuditEvent(ctx, body)
		return err
	})
	if err != nil {
		log.Error("rabbitmq consumer connection failed", "error", err)
		os.Exit(1)
	}
	defer consumer.Close()

	log.Info("audit worker started")
	if err := consumer.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		log.Error("audit worker stopped with error", "error", err)
		os.Exit(1)
	}
}
