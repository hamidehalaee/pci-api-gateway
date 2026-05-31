# Data Change Ledger / Audit Log Engine

Production-oriented append-only audit-log service for recording business data changes with PCI-aware sanitization, validation, idempotency, correlation tracking, and optional asynchronous ingestion.

**This project is PCI-aware, not PCI-certified.** It can help produce auditability and PCI DSS Requirement 10-style logging evidence, but it does not satisfy PCI DSS by itself and must not be described as PCI DSS compliant without an assessor-validated compliance program.

## 1. Project Overview

This service records append-only audit events for business data changes such as payment-method status changes, account configuration changes, and administrative actions.

- [x] Synchronous audit event creation through `POST /audit-events`
- [x] Asynchronous audit event publishing through `POST /audit-events/async`
- [x] Worker-based RabbitMQ consumption through `cmd/worker`
- [x] PostgreSQL JSONB storage for sanitized snapshots
- [x] Redis idempotency and correlation tracking
- [x] Recursive masking and validation for sensitive fields
- [ ] Formal PCI DSS assessment
- [ ] Production deployment hardening evidence package

## 2. Architecture Goals

- [x] Keep the audit repository append-only: create and query only.
- [x] Reject CVV/CVC and unsafe full PAN before storage.
- [x] Redact passwords, access tokens, refresh tokens, API keys, secret keys, bearer tokens, and authorization headers.
- [x] Avoid logging raw request bodies.
- [x] Keep Redis free of cardholder data.
- [x] Keep RabbitMQ messages free of unsafe cardholder data.
- [x] Use clean architecture boundaries and repository pattern.
- [ ] Add organization-specific retention and legal hold policies.

### High-Level Architecture

```mermaid
flowchart LR
    API[Gin API] --> App[Application Service]
    App --> Mask[Masking / Validation]
    Mask --> Repo[Audit Repository]
    Repo --> PG[(PostgreSQL JSONB)]
    App --> Redis[(Redis)]
    App --> Rabbit[RabbitMQ Publisher]

    Redis -. idempotency / correlation / rate limit .-> App
    Rabbit -. async audit event .-> Worker[Worker]
    Worker --> App
```

## 3. Tech Stack

- [x] Go
- [x] Gin HTTP router
- [x] GORM
- [x] PostgreSQL
- [x] Redis
- [x] RabbitMQ
- [x] Docker Compose
- [x] golang-migrate-compatible SQL migrations
- [x] Unit tests
- [x] Optional PostgreSQL integration test through `POSTGRES_TEST_DSN`

## 4. PCI-Aware Disclaimer

**This project is PCI-aware, not PCI-certified.**

- [x] The service documents PCI scope assumptions.
- [x] The service rejects CVV/CVC.
- [x] The service rejects unsafe PAN in audit payloads.
- [x] The service masks/redacts sensitive fields before storage.
- [ ] A QSA has not reviewed this implementation.
- [ ] This repository is not an ROC, AOC, SAQ, or compliance attestation.

## 5. PCI Scope Assumptions

- The audit service should not receive CVV or full PAN.
- If the service receives CVV or unsafe PAN, the request is rejected and should be investigated.
- Redis is used only for idempotency, correlation IDs, event IDs, and rate-limit counters.
- RabbitMQ is used only for sanitized audit events.
- DLQs must be treated as sensitive because failed messages may contain unsafe payloads if an upstream bug bypasses controls.
- PostgreSQL stores sanitized audit metadata and JSON snapshots, not raw payment payloads.

### PCI Scope Boundary

```mermaid
flowchart TB
    subgraph CDE[PCI-Relevant Boundary]
        API[Audit API]
        Worker[Audit Worker]
        PG[(PostgreSQL Audit Events)]
    end

    subgraph NoCHD[Must Not Receive CVV / Full PAN]
        Redis[(Redis)]
        MQ[RabbitMQ Queue]
        Logs[Application Logs]
        Metrics[Metrics / Traces]
    end

    Client[Business Service] -->|token, last4, maskedCardNumber only| API
    API --> PG
    API -. no CHD .-> Redis
    API -. sanitized only .-> MQ
    Worker --> PG
    API -. no raw bodies .-> Logs
    API -. no CHD labels .-> Metrics

    Unsafe[CVV / Full PAN] -. reject .-> API
```

## 6. Cardholder Data Handling Rules

- [x] This service must not store CVV.
- [x] This service must not store full PAN.
- [x] This service should store tokens, `last4`, `maskedCardNumber`, `correlationId`, and `traceId`.
- [x] Full PAN detection uses key-name checks, numeric length checks, and Luhn validation.
- [x] Masked card display values must use `************1111`.
- [x] Raw payment payloads are not allowed in snapshots, RabbitMQ messages, Redis values, logs, metrics, or traces.
- [ ] Add deployment-specific data retention controls.

## 7. Sensitive Data Masking Rules

Default sensitive field names:

- `cvv`, `cvc`, `cardSecurityCode`
- `cardNumber`, `pan`, `primaryAccountNumber`
- `password`
- `accessToken`, `refreshToken`, `token`, `bearerToken`
- `secretKey`, `apiKey`
- `authorization`

Implemented behavior:

- [x] CVV/CVC fields are rejected.
- [x] Unsafe full PAN is rejected during audit request validation.
- [x] Passwords are replaced with `[REDACTED]`.
- [x] Tokens and authorization secrets are replaced with `[REDACTED]`.
- [x] Secret keys and API keys are replaced with `[REDACTED]`.
- [x] Recursive masking supports nested JSON objects.
- [x] Arrays are inspected recursively.

### Sensitive Data Validation Flow

```mermaid
flowchart LR
    Request[Audit Request] --> Detect[Detect CVV / PAN / Secrets]
    Detect -->|CVV or unsafe PAN| Reject[Reject 400]
    Detect -->|passwords / tokens / keys| Mask[Redact Sensitive Values]
    Detect -->|safe fields| Keep[Keep Safe Metadata]
    Mask --> Validate[Validate Required Fields]
    Keep --> Validate
    Validate --> Store[Store Safe Audit Event]

    classDef blocked fill:#fee2e2,stroke:#dc2626,color:#111827
    classDef safe fill:#ecfdf5,stroke:#059669,color:#111827
    class Reject blocked
    class Store safe
```

## 8. API Documentation

### `POST /audit-events`

Creates an audit event synchronously.

```json
{
  "entityType": "PaymentMethod",
  "entityId": "pm_123",
  "action": "UPDATED",
  "actorId": "user_123",
  "actorType": "MERCHANT_ADMIN",
  "correlationId": "corr_123",
  "traceId": "trace_123",
  "idempotencyKey": "idem_123",
  "beforeSnapshot": {
    "maskedCardNumber": "************1111",
    "status": "ACTIVE"
  },
  "afterSnapshot": {
    "maskedCardNumber": "************1111",
    "status": "DISABLED"
  },
  "changedFields": ["status"]
}
```

### `POST /audit-events/async`

Validates and sanitizes the event, then publishes it to RabbitMQ.

### `GET /audit-events/:id`

Returns one audit event by UUID.

### `GET /audit-events`

Supported filters: `entityType`, `entityId`, `actorId`, `actorType`, `correlationId`, `traceId`, `action`, `fromDate`, `toDate`, `limit`, `offset`.

### `GET /health`

Returns process health.

### `GET /ready`

Checks PostgreSQL, Redis, and RabbitMQ connectivity.

## 9. PostgreSQL Schema

The migration creates `audit_events` with:

- `id UUID PRIMARY KEY`
- `entity_type`, `entity_id`, `action`, `actor_id`, `actor_type`, `correlation_id`
- nullable `trace_id`
- nullable unique `idempotency_key`
- nullable `before_snapshot JSONB`
- nullable `after_snapshot JSONB`
- required `changed_fields JSONB`
- `created_at TIMESTAMPTZ NOT NULL DEFAULT now()`

Indexes:

- [x] `(entity_type, entity_id)`
- [x] `actor_id`
- [x] `correlation_id`
- [x] `trace_id`
- [x] `created_at`
- [x] `action`
- [x] Partial unique index on `idempotency_key WHERE idempotency_key IS NOT NULL`

Append-only rule:

- [x] No update API.
- [x] No delete API.
- [x] Repository exposes `Create`, `GetByID`, and `Query` only.
- [ ] Production DB roles should deny `UPDATE` and `DELETE` on `audit_events` to application users.

## 10. Redis Usage

- [x] Idempotency key mapping: `audit:idempotency:{idempotencyKey}`
- [x] Correlation tracking: `audit:correlation:{correlationId}`
- [x] Rate limiting: `audit:rate:{actorId}`
- [x] TTLs are configurable.
- [x] Redis values are event IDs, counters, or correlation references only.
- [ ] Production Redis should use TLS/authentication and private networking.

## 11. RabbitMQ Usage

- [x] Exchange: `audit.exchange`
- [x] Queue: `audit.events.queue`
- [x] Routing key: `audit.event.created`
- [x] DLQ: `audit.events.dlq`
- [x] Durable exchange and queues
- [x] Persistent messages
- [x] Publisher confirms where available
- [x] Worker consumer in `cmd/worker`
- [x] Retry headers and DLQ route after max retries

### Async Audit Flow

```mermaid
flowchart LR
    API[API /audit-events/async] --> Validate[Masking / Validation]
    Validate -->|safe event| MQ[RabbitMQ audit.events.queue]
    MQ --> Worker[Audit Worker]
    Worker --> Revalidate[Re-validate / Re-sanitize]
    Revalidate --> PG[(PostgreSQL)]
    Revalidate -->|failure after retries| DLQ[audit.events.dlq]
```

## 12. Local Development

```bash
cp .env.example .env
docker compose up --build
```

Useful endpoints:

- API: `http://localhost:8080`
- RabbitMQ UI: `http://localhost:15672`
- PostgreSQL: `localhost:5432`
- Redis: `localhost:6379`

## 13. Running Tests

```bash
go test ./...
docker compose config
```

Venom end-to-end tests against the full Compose stack:

```bash
API_PUBLISHED_PORT=18080 \
POSTGRES_PUBLISHED_PORT=15432 \
REDIS_PUBLISHED_PORT=16379 \
RABBITMQ_PUBLISHED_PORT=15673 \
RABBITMQ_MANAGEMENT_PUBLISHED_PORT=15674 \
docker compose --profile e2e up --build --abort-on-container-exit --exit-code-from venom venom
```

Venom end-to-end tests against an already-running local API:

```bash
venom run tests/e2e/*.venom.yml --var api_url=http://localhost:8080 --format=xml --output-dir=test-results
```

Optional PostgreSQL repository integration test:

```bash
POSTGRES_TEST_DSN='host=localhost port=5432 user=audit password=audit dbname=audit_ledger sslmode=disable' go test ./internal/audit/infrastructure/postgres
```

## 14. Security Checklist

- [x] Reject CVV/CVC.
- [x] Reject unsafe full PAN.
- [x] Redact passwords, tokens, authorization headers, API keys, and secret keys.
- [x] Avoid raw request body logging.
- [x] Use TLS-ready service boundaries.
- [x] Use Redis TTLs.
- [x] Use RabbitMQ persistent messages.
- [x] Keep repository append-only.
- [ ] Enforce TLS for PostgreSQL, Redis, RabbitMQ, and ingress in production.
- [ ] Enforce RBAC and least privilege DB permissions.
- [ ] Enable centralized monitoring, alerting, and tamper-resistant audit retention.
- [ ] Enable dependency scanning, container scanning, and vulnerability scanning in CI.

## 15. QSA Review Questions

- Does this service ever receive CVV or full PAN?
- What evidence proves CVV and unsafe PAN are rejected?
- What evidence proves logs do not contain raw request bodies?
- What fields are stored in PostgreSQL JSONB snapshots?
- Are Redis, RabbitMQ, DLQ, logs, metrics, and traces free of cardholder data?
- Are database roles prevented from updating or deleting audit events?
- Are administrative actions audited with actor, correlation, and trace metadata?
- How are queue retries, DLQ inspection, and incident response handled?
- How are retention, access control, backups, encryption, and vulnerability management implemented?

## 16. Future Hardening

- [ ] Add OpenTelemetry with strict attribute allowlists.
- [ ] Add mTLS/service identity between internal services.
- [ ] Add DB role migration that grants only `INSERT` and `SELECT` to the application role.
- [ ] Add tamper-evident hash chaining for audit rows.
- [ ] Add object-lock/WORM export for long-term audit evidence.
- [ ] Add CI jobs for SAST, dependency scanning, image scanning, and migration validation.
- [ ] Add load tests and backpressure policies for RabbitMQ consumers.
- [ ] Add formal threat model and PCI DSS v4.0.1 control mapping.
