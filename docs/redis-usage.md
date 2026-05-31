# Redis Usage

Redis is used only for short-lived operational state.

## Idempotency

Key: `audit:idempotency:{idempotencyKey}`

Value: audit event UUID

Behavior:

- Check before insert.
- Return the existing event when the key maps to a stored event.
- Store the mapping after successful insert.
- Expire using `AUDIT_IDEMPOTENCY_TTL_SECONDS`.

## Correlation Tracking

Key: `audit:correlation:{correlationId}`

Value: recent audit event UUIDs in a bounded list

Behavior:

- Add event IDs after successful create.
- Keep the list short.
- Expire using `AUDIT_CORRELATION_TTL_SECONDS`.

## Rate Limiting

Key: `audit:rate:{actorId}`

Behavior:

- Fixed-window counter.
- Controlled by `AUDIT_RATE_LIMIT_ENABLED`, `AUDIT_RATE_LIMIT_MAX_REQUESTS`, and `AUDIT_RATE_LIMIT_WINDOW_SECONDS`.

Redis must not store cardholder data, raw payment payloads, credentials, authorization headers, or sensitive PII.
