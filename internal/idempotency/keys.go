package idempotency

import "fmt"

func AuditIdempotencyKey(key string) string {
	return fmt.Sprintf("audit:idempotency:%s", key)
}

func AuditCorrelationKey(correlationID string) string {
	return fmt.Sprintf("audit:correlation:%s", correlationID)
}

func AuditRateKey(actorID string) string {
	return fmt.Sprintf("audit:rate:%s", actorID)
}
