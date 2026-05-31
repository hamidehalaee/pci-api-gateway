# RabbitMQ Flow

RabbitMQ is used for asynchronous audit ingestion.

- Exchange: `audit.exchange`
- Queue: `audit.events.queue`
- Routing key: `audit.event.created`
- DLQ: `audit.events.dlq`
- DLQ routing key: `audit.event.failed`

```mermaid
sequenceDiagram
    participant API as API
    participant MQ as RabbitMQ
    participant W as Worker
    participant PG as PostgreSQL
    participant DLQ as DLQ

    API->>API: Validate and sanitize event
    API->>MQ: Publish persistent message
    MQ-->>API: Publisher confirm
    MQ->>W: Deliver message
    W->>W: Decode, validate, sanitize
    W->>PG: Insert append-only audit event
    W-->>MQ: Ack
    W-->>MQ: Retry on transient failure
    W->>DLQ: Route after max retries
```

Messages must not contain CVV, full PAN, raw payment payloads, credentials, authorization headers, or sensitive PII.
