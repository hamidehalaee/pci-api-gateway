# Venom End-to-End Tests

These suites exercise the running API, PostgreSQL, Redis, RabbitMQ, and worker together.

Covered paths:

- `GET /health`
- `GET /ready`
- synchronous `POST /audit-events`
- `GET /audit-events/:id`
- query filters through `GET /audit-events`
- idempotency reuse
- CVV rejection
- unsafe PAN rejection
- sensitive field redaction
- async `POST /audit-events/async` and worker persistence

Run against a local stack:

```bash
docker compose up --build -d postgres redis rabbitmq migrate api worker
venom run tests/e2e/*.venom.yml --var api_url=http://localhost:8080 --format=xml --output-dir=test-results
```

Run through Docker Compose:

```bash
API_PUBLISHED_PORT=18080 \
POSTGRES_PUBLISHED_PORT=15432 \
REDIS_PUBLISHED_PORT=16379 \
RABBITMQ_PUBLISHED_PORT=15673 \
RABBITMQ_MANAGEMENT_PUBLISHED_PORT=15674 \
docker compose --profile e2e up --build --abort-on-container-exit --exit-code-from venom venom
```

The suites assume the service is PCI-aware, not PCI-certified. They verify that unsafe payloads are rejected and that expected sanitized values are persisted, but they are not PCI DSS compliance evidence by themselves.
