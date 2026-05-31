package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	AppEnv   string
	HTTPPort string

	Postgres PostgresConfig
	Redis    RedisConfig
	RabbitMQ RabbitMQConfig
	Audit    AuditConfig
}

type PostgresConfig struct {
	Host     string
	Port     string
	User     string
	Password string
	Database string
	SSLMode  string
}

func (c PostgresConfig) DSN() string {
	return fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		c.Host,
		c.Port,
		c.User,
		c.Password,
		c.Database,
		c.SSLMode,
	)
}

type RedisConfig struct {
	Addr     string
	Password string
	DB       int
}

type RabbitMQConfig struct {
	URL string
}

type AuditConfig struct {
	IdempotencyTTL time.Duration
	CorrelationTTL time.Duration

	RateLimitEnabled       bool
	RateLimitMaxRequests   int
	RateLimitWindowSeconds int

	SensitiveFieldNames []string
}

func Load() Config {
	return Config{
		AppEnv:   getenv("APP_ENV", "local"),
		HTTPPort: getenv("HTTP_PORT", "8080"),
		Postgres: PostgresConfig{
			Host:     getenv("POSTGRES_HOST", "localhost"),
			Port:     getenv("POSTGRES_PORT", "5432"),
			User:     getenv("POSTGRES_USER", "audit"),
			Password: getenv("POSTGRES_PASSWORD", "audit"),
			Database: getenv("POSTGRES_DB", "audit_ledger"),
			SSLMode:  getenv("POSTGRES_SSL_MODE", "disable"),
		},
		Redis: RedisConfig{
			Addr:     getenv("REDIS_ADDR", "localhost:6379"),
			Password: getenv("REDIS_PASSWORD", ""),
			DB:       getenvInt("REDIS_DB", 0),
		},
		RabbitMQ: RabbitMQConfig{
			URL: getenv("RABBITMQ_URL", "amqp://audit:audit@localhost:5672/"),
		},
		Audit: AuditConfig{
			IdempotencyTTL:         time.Duration(getenvInt("AUDIT_IDEMPOTENCY_TTL_SECONDS", 86400)) * time.Second,
			CorrelationTTL:         time.Duration(getenvInt("AUDIT_CORRELATION_TTL_SECONDS", 86400)) * time.Second,
			RateLimitEnabled:       getenvBool("AUDIT_RATE_LIMIT_ENABLED", true),
			RateLimitMaxRequests:   getenvInt("AUDIT_RATE_LIMIT_MAX_REQUESTS", 120),
			RateLimitWindowSeconds: getenvInt("AUDIT_RATE_LIMIT_WINDOW_SECONDS", 60),
			SensitiveFieldNames:    splitCSV(getenv("SENSITIVE_FIELD_NAMES", "")),
		},
	}
}

func getenv(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

func getenvInt(key string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func getenvBool(key string, fallback bool) bool {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func splitCSV(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}
