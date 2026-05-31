# PCI Scoping Notes

**This project is PCI-aware, not PCI-certified.**

The service is intended to store audit evidence, not raw payment payloads. It helps with PCI DSS Requirement 10-style auditability, but PCI DSS compliance depends on the full environment, policies, operations, network segmentation, access control, evidence, and assessor review.

Scope assumptions:

- The audit service must not receive CVV/CVC.
- The audit service must not store full PAN.
- Tokenized payment method IDs, last four digits, masked card numbers, correlation IDs, and trace IDs are acceptable audit metadata when business-justified.
- Redis must not contain cardholder data.
- RabbitMQ messages must not contain unsafe cardholder data.
- DLQs must be handled as sensitive because failed messages can preserve malformed or unsafe inputs.
- Logs must never contain raw request bodies.

```mermaid
flowchart LR
    Payment[Payment Service] -->|sanitized audit event| Audit[Audit Ledger]
    Payment -. CVV / full PAN forbidden .-> Reject[Reject]
    Audit --> PG[(PostgreSQL)]
    Audit -. event IDs only .-> Redis[(Redis)]
    Audit -. sanitized only .-> Rabbit[RabbitMQ]
    Audit -. no raw bodies .-> Logs[Logs]
```

QSA-facing evidence should include tests for rejection/redaction, log samples, schema review, queue payload samples, Redis key review, access-control evidence, and DB privilege review.
