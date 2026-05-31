package redis

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hamilton/pci-api-gateway/internal/config"
	goredis "github.com/redis/go-redis/v9"
)

type Store struct {
	client      *goredis.Client
	rateEnabled bool
	rateMax     int
	rateWindow  time.Duration
}

type StoreConfig struct {
	RateLimitEnabled       bool
	RateLimitMaxRequests   int
	RateLimitWindowSeconds int
}

func NewClient(cfg config.RedisConfig) *goredis.Client {
	return goredis.NewClient(&goredis.Options{
		Addr:     cfg.Addr,
		Password: cfg.Password,
		DB:       cfg.DB,
	})
}

func NewStore(client *goredis.Client, cfg StoreConfig) *Store {
	if cfg.RateLimitMaxRequests <= 0 {
		cfg.RateLimitMaxRequests = 120
	}
	if cfg.RateLimitWindowSeconds <= 0 {
		cfg.RateLimitWindowSeconds = 60
	}
	return &Store{
		client:      client,
		rateEnabled: cfg.RateLimitEnabled,
		rateMax:     cfg.RateLimitMaxRequests,
		rateWindow:  time.Duration(cfg.RateLimitWindowSeconds) * time.Second,
	}
}

func (s *Store) Ping(ctx context.Context) error {
	return s.client.Ping(ctx).Err()
}

func (s *Store) Close() error {
	return s.client.Close()
}

func (s *Store) GetEventID(ctx context.Context, key string) (uuid.UUID, bool, error) {
	value, err := s.client.Get(ctx, idempotencyKey(key)).Result()
	if err == goredis.Nil {
		return uuid.Nil, false, nil
	}
	if err != nil {
		return uuid.Nil, false, err
	}
	id, err := uuid.Parse(value)
	if err != nil {
		return uuid.Nil, false, err
	}
	return id, true, nil
}

func (s *Store) SetEventID(ctx context.Context, key string, eventID uuid.UUID, ttl time.Duration) error {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	return s.client.Set(ctx, idempotencyKey(key), eventID.String(), ttl).Err()
}

func (s *Store) AddEventID(ctx context.Context, correlationID string, eventID uuid.UUID, ttl time.Duration) error {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	key := correlationKey(correlationID)
	pipe := s.client.TxPipeline()
	pipe.LPush(ctx, key, eventID.String())
	pipe.LTrim(ctx, key, 0, 99)
	pipe.Expire(ctx, key, ttl)
	_, err := pipe.Exec(ctx)
	return err
}

func (s *Store) ListEventIDs(ctx context.Context, correlationID string) ([]uuid.UUID, error) {
	values, err := s.client.LRange(ctx, correlationKey(correlationID), 0, -1).Result()
	if err != nil {
		return nil, err
	}

	ids := make([]uuid.UUID, 0, len(values))
	for _, value := range values {
		id, err := uuid.Parse(value)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func (s *Store) Allow(ctx context.Context, actorID string) (bool, error) {
	if !s.rateEnabled {
		return true, nil
	}
	key := rateKey(actorID)
	count, err := s.client.Incr(ctx, key).Result()
	if err != nil {
		return false, err
	}
	if count == 1 {
		if err := s.client.Expire(ctx, key, s.rateWindow).Err(); err != nil {
			return false, err
		}
	}
	return count <= int64(s.rateMax), nil
}

func idempotencyKey(key string) string {
	return fmt.Sprintf("audit:idempotency:%s", key)
}

func correlationKey(correlationID string) string {
	return fmt.Sprintf("audit:correlation:%s", correlationID)
}

func rateKey(actorID string) string {
	return fmt.Sprintf("audit:rate:%s", actorID)
}
