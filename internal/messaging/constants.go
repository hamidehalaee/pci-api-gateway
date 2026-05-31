package messaging

const (
	AuditExchange       = "audit.exchange"
	AuditQueue          = "audit.events.queue"
	AuditDLQ            = "audit.events.dlq"
	AuditRoutingKey     = "audit.event.created"
	AuditDLQRoutingKey  = "audit.event.failed"
	RetryCountHeader    = "x-retry-count"
	MaxRetryCountHeader = "x-max-retry-count"
)
