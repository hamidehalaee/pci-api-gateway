package main

import (
	"context"
	"errors"
	"log/slog"
	stdhttp "net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/hamilton/pci-api-gateway/internal/audit/application"
	"github.com/hamilton/pci-api-gateway/internal/audit/infrastructure/postgres"
	"github.com/hamilton/pci-api-gateway/internal/audit/infrastructure/rabbitmq"
	infraredis "github.com/hamilton/pci-api-gateway/internal/audit/infrastructure/redis"
	audithttp "github.com/hamilton/pci-api-gateway/internal/audit/transport/http"
	"github.com/hamilton/pci-api-gateway/internal/config"
	"github.com/hamilton/pci-api-gateway/internal/database"
	"github.com/hamilton/pci-api-gateway/internal/logger"
	"github.com/hamilton/pci-api-gateway/internal/masking"
)

func main() {
	cfg := config.Load()
	log := logger.New(cfg.AppEnv)
	ctx := context.Background()

	db, err := database.ConnectPostgres(ctx, cfg.Postgres)
	if err != nil {
		log.Error("postgres connection failed", "error", err)
		os.Exit(1)
	}

	redisClient := infraredis.NewClient(cfg.Redis)
	redisStore := infraredis.NewStore(redisClient, infraredis.StoreConfig{
		RateLimitEnabled:       cfg.Audit.RateLimitEnabled,
		RateLimitMaxRequests:   cfg.Audit.RateLimitMaxRequests,
		RateLimitWindowSeconds: cfg.Audit.RateLimitWindowSeconds,
	})
	defer redisStore.Close()

	publisher, err := rabbitmq.DialPublisher(cfg.RabbitMQ.URL)
	if err != nil {
		log.Error("rabbitmq publisher connection failed", "error", err)
		os.Exit(1)
	}
	defer publisher.Close()

	service := application.NewService(application.Dependencies{
		Repository:       postgres.NewRepository(db),
		IdempotencyStore: redisStore,
		CorrelationStore: redisStore,
		RateLimiter:      redisStore,
		Publisher:        publisher,
		Sanitizer:        masking.NewSanitizer(cfg.Audit.SensitiveFieldNames),
		Config: application.ServiceConfig{
			IdempotencyTTL:      cfg.Audit.IdempotencyTTL,
			CorrelationTTL:      cfg.Audit.CorrelationTTL,
			RateLimitingEnabled: cfg.Audit.RateLimitEnabled,
		},
	})

	readiness := audithttp.ReadinessFunc(func(ctx context.Context) map[string]error {
		return map[string]error{
			"postgres": database.PingPostgres(ctx, db),
			"redis":    redisStore.Ping(ctx),
			"rabbitmq": rabbitmq.HealthCheck(cfg.RabbitMQ.URL),
		}
	})

	server := &stdhttp.Server{
		Addr:              ":" + cfg.HTTPPort,
		Handler:           audithttp.NewRouter(service, readiness),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Info("api server listening", "port", cfg.HTTPPort)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, stdhttp.ErrServerClosed) {
			log.Error("api server failed", "error", err)
			os.Exit(1)
		}
	}()

	waitForShutdown(log, server)
}

func waitForShutdown(log *slog.Logger, server *stdhttp.Server) {
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Error("api server shutdown failed", "error", err)
	}
}
