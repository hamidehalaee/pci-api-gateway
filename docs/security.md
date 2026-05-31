# Security

Security rules implemented by the service:

- CVV/CVC keys are rejected.
- Unsafe full PAN is detected by key names, 13-19 digit checks, and the Luhn algorithm.
- Passwords, access tokens, refresh tokens, bearer tokens, authorization headers, API keys, and secret keys are redacted.
- Recursive inspection covers nested objects and arrays.
- Gin logging intentionally avoids raw request bodies.
- The repository has no update/delete methods.
- Redis values are short-lived and must not contain cardholder data.
- RabbitMQ messages are sanitized before publishing and revalidated by the worker.

Production expectations:

- Terminate TLS at ingress and use TLS to PostgreSQL, Redis, and RabbitMQ where supported.
- Use private networking and security groups/firewalls.
- Use RBAC and least privilege for application, migration, and operator identities.
- Use centralized monitoring without unsafe labels or raw payload capture.
- Use backups with encryption and access auditing.
- Use dependency, container, and vulnerability scanning.
- Treat DLQ inspection as a sensitive operational workflow.

Sensitive values must not appear in source control, logs, metrics, traces, Redis, RabbitMQ, PostgreSQL snapshots, or test fixtures.
