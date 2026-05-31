CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

CREATE TABLE IF NOT EXISTS audit_events (
    id UUID PRIMARY KEY,
    entity_type VARCHAR(128) NOT NULL,
    entity_id VARCHAR(256) NOT NULL,
    action VARCHAR(32) NOT NULL,
    actor_id VARCHAR(256) NOT NULL,
    actor_type VARCHAR(128) NOT NULL,
    correlation_id VARCHAR(256) NOT NULL,
    trace_id VARCHAR(256) NULL,
    idempotency_key VARCHAR(256) NULL,
    before_snapshot JSONB NULL,
    after_snapshot JSONB NULL,
    changed_fields JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_audit_events_entity ON audit_events (entity_type, entity_id);
CREATE INDEX IF NOT EXISTS idx_audit_events_actor_id ON audit_events (actor_id);
CREATE INDEX IF NOT EXISTS idx_audit_events_correlation_id ON audit_events (correlation_id);
CREATE INDEX IF NOT EXISTS idx_audit_events_trace_id ON audit_events (trace_id);
CREATE INDEX IF NOT EXISTS idx_audit_events_created_at ON audit_events (created_at);
CREATE INDEX IF NOT EXISTS idx_audit_events_action ON audit_events (action);
CREATE UNIQUE INDEX IF NOT EXISTS idx_audit_events_idempotency_key
    ON audit_events (idempotency_key)
    WHERE idempotency_key IS NOT NULL;

ALTER TABLE audit_events
    ADD CONSTRAINT audit_events_action_check
    CHECK (action IN ('CREATED', 'UPDATED', 'DELETED'));
