package redis

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
)

func TestStoreIdempotencyKey(t *testing.T) {
	store, closeFn := newTestStore(t)
	defer closeFn()

	eventID := uuid.New()
	if err := store.SetEventID(context.Background(), "idem_123", eventID, time.Minute); err != nil {
		t.Fatalf("set idempotency failed: %v", err)
	}

	got, ok, err := store.GetEventID(context.Background(), "idem_123")
	if err != nil {
		t.Fatalf("get idempotency failed: %v", err)
	}
	if !ok || got != eventID {
		t.Fatalf("expected idempotency mapping %s, got %s ok=%v", eventID, got, ok)
	}
}

func TestDetectsDuplicateIdempotencyKey(t *testing.T) {
	store, closeFn := newTestStore(t)
	defer closeFn()

	eventID := uuid.New()
	if err := store.SetEventID(context.Background(), "idem_dup", eventID, time.Minute); err != nil {
		t.Fatalf("set idempotency failed: %v", err)
	}
	_, ok, err := store.GetEventID(context.Background(), "idem_dup")
	if err != nil {
		t.Fatalf("get idempotency failed: %v", err)
	}
	if !ok {
		t.Fatalf("expected duplicate idempotency key to be detected")
	}
}

func TestStoresCorrelationEventIDs(t *testing.T) {
	store, closeFn := newTestStore(t)
	defer closeFn()

	first := uuid.New()
	second := uuid.New()
	if err := store.AddEventID(context.Background(), "corr_123", first, time.Minute); err != nil {
		t.Fatalf("add first correlation failed: %v", err)
	}
	if err := store.AddEventID(context.Background(), "corr_123", second, time.Minute); err != nil {
		t.Fatalf("add second correlation failed: %v", err)
	}

	got, err := store.ListEventIDs(context.Background(), "corr_123")
	if err != nil {
		t.Fatalf("list correlation failed: %v", err)
	}
	if len(got) != 2 || got[0] != second || got[1] != first {
		t.Fatalf("unexpected correlation order: %v", got)
	}
}

func newTestStore(t *testing.T) (*Store, func()) {
	t.Helper()
	server, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis failed: %v", err)
	}
	client := goredis.NewClient(&goredis.Options{Addr: server.Addr()})
	store := NewStore(client, StoreConfig{
		RateLimitEnabled:       true,
		RateLimitMaxRequests:   10,
		RateLimitWindowSeconds: 60,
	})
	return store, func() {
		_ = store.Close()
		server.Close()
	}
}
