# Tests

Cross-package and environment-backed integration tests can live here.

Current test coverage is colocated with packages for:

- masking and PAN/CVV validation
- application validation use cases
- append-only repository contract
- optional PostgreSQL repository integration through `POSTGRES_TEST_DSN`
- Redis idempotency and correlation behavior
- RabbitMQ publish/consume helpers and DLQ retry decision logic
- Gin HTTP handlers
