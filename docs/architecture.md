# Architecture

The service follows clean architecture boundaries:

- `internal/audit/domain`: audit event model, repository contracts, and domain errors.
- `internal/audit/application`: use cases for create, async create, query, validation, publishing, and consumption.
- `internal/audit/infrastructure/postgres`: GORM-backed append-only repository.
- `internal/audit/infrastructure/redis`: idempotency, correlation tracking, and rate limiting.
- `internal/audit/infrastructure/rabbitmq`: durable publisher/consumer setup with retry and DLQ handling.
- `internal/audit/transport/http`: Gin handlers and HTTP error mapping.

```mermaid
flowchart TD
    HTTP[Gin Transport] --> UseCases[Application Use Cases]
    UseCases --> Domain[Domain Contracts]
    UseCases --> Masking[Masking / PAN Detection]
    UseCases --> Validation[Payload Validation]
    UseCases --> RepoPort[Repository Port]
    UseCases --> IdemPort[Idempotency Port]
    UseCases --> PubPort[Publisher Port]
    RepoPort --> PG[GORM PostgreSQL Adapter]
    IdemPort --> Redis[Redis Adapter]
    PubPort --> MQ[RabbitMQ Adapter]
```

Append-only design is enforced at the application boundary by exposing no update or delete API. Production database users should also be denied direct `UPDATE` and `DELETE` privileges.
