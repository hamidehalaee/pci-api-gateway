# PCI API Gateway

Backend payment and routing service designed for PCI DSS v4.0.1-aware handling of payment API traffic, provider routing, tokenization boundaries, and operational auditability.

**This project is PCI-aware, not PCI-certified.** This README describes security intent, engineering rules, and review questions. It is not a PCI DSS Report on Compliance, Attestation of Compliance, Self-Assessment Questionnaire, or substitute for a Qualified Security Assessor (QSA) review.

## Documentation Style

This documentation is written for backend engineers, security reviewers, infrastructure owners, and QSA-facing evidence preparation.

- Use `must` for mandatory security rules.
- Use `should` for strongly recommended controls that may vary by deployment.
- Use `may` for optional implementation choices.
- Use `CHD` for cardholder data and `SAD` for sensitive authentication data.
- Prefer explicit data-flow statements over broad compliance claims.
- Keep examples synthetic; never include real PAN, CVV, expiry date, tokens, credentials, or customer payment data.
- Update the diagrams whenever payment flow, storage, logging, queueing, or scope boundaries change.

### Diagram Legend

```mermaid
flowchart LR
    Scope[In-scope / CDE candidate]
    External[External PCI-relevant service]
    Out[Designed out of CHD scope]
    Store[(Sensitive or payment metadata store)]

    Scope -->|allowed payment flow over TLS| External
    Scope -. no CHD / sanitized only .-> Out
    Scope -->|encrypted metadata only| Store

    classDef scope fill:#fff1f2,stroke:#be123c,color:#111827
    classDef external fill:#eff6ff,stroke:#2563eb,color:#111827
    classDef out fill:#ecfdf5,stroke:#059669,color:#111827
    classDef store fill:#fefce8,stroke:#ca8a04,color:#111827

    class Scope scope
    class External external
    class Out out
    class Store store
```

## 1. Project Overview

PCI API Gateway is intended to sit between merchant-facing applications and payment processors, tokenization services, fraud systems, and internal settlement or reporting services.

Primary responsibilities:

- Accept payment-related API requests over TLS.
- Validate and route requests to approved payment providers.
- Prefer tokenized payment instruments over raw cardholder data.
- Keep cardholder data out of logs, queues, metrics, traces, caches, and dead-letter queues.
- Provide audit trails for sensitive operational actions.
- Separate payment components from non-payment components wherever practical.

The service should be treated as part of the Cardholder Data Environment (CDE) when it receives, processes, transmits, or can impact the security of cardholder data.

## 2. Architecture Goals

- Minimize PCI scope by reducing the systems that can receive, process, store, or transmit cardholder data.
- Prefer tokenization and processor-hosted capture flows instead of direct PAN handling.
- Avoid storing Primary Account Number (PAN) unless there is a documented business need and approved encryption/key management design.
- Never store Card Verification Value (CVV/CVC/CID).
- Use secure configuration defaults for local, staging, and production environments.
- Use strong access control, least privilege, and MFA for administrative access.
- Maintain clear evidence paths for QSA review, including diagrams, data flows, logging rules, and control ownership.

### High-Level Architecture

```mermaid
flowchart LR
    Client[Merchant App / Client] -->|TLS| Gateway[PCI API Gateway]
    Gateway --> Validator[Request Validation]
    Gateway --> Router[Payment Router]
    Router -->|TLS| Processor[Payment Processor]
    Router -->|TLS| TokenVault[Tokenization Service / Vault]
    Gateway --> Audit[Audit Log Sink]
    Gateway --> Metrics[Metrics / Tracing]
    Gateway --> Redis[Redis / Queue]

    Validator -. no raw body logging .-> Audit
    Gateway -. no CHD .-> Metrics
    Gateway -. no CHD .-> Redis
```

## 3. PCI Scope Assumptions

Assumptions for scoping discussions:

- Any component that receives raw PAN, expiry date, cardholder name, service code, or sensitive authentication data may be in PCI scope.
- Any component that stores, processes, transmits, routes, decrypts, can modify security controls for, or administers in-scope systems may be in scope.
- This gateway is in scope if it accepts raw payment card data directly.
- Redis, queues, dead-letter queues (DLQs), logs, metrics, and traces are intended to remain out of cardholder data scope by design and must not contain cardholder data.
- Non-payment services are out of scope only if they are segmented and cannot impact the security of the CDE.
- Actual PCI scope must be validated by a QSA or the organization responsible for PCI DSS compliance.

## 4. Cardholder Data Flow

Expected preferred flow:

1. Client collects payment details using a processor-hosted field, iframe, SDK, or tokenization service.
2. Client sends only a token or payment method reference to this gateway.
3. Gateway validates the request, authenticates the caller, and applies rate limits.
4. Gateway routes the tokenized request to the selected processor.
5. Gateway receives authorization, capture, refund, or failure response.
6. Gateway stores only non-sensitive transaction metadata required for reconciliation and support.

If raw card data is ever accepted, it must be handled only in a tightly controlled path and never written to durable application storage, logs, queues, metrics, traces, or DLQs.

### Cardholder Data Flow

```mermaid
sequenceDiagram
    participant C as Client
    participant T as Tokenization Service
    participant G as PCI API Gateway
    participant P as Payment Processor
    participant A as Audit Logs

    C->>T: Submit PAN/CVV over TLS
    T-->>C: Return payment token
    C->>G: Payment request with token
    G->>G: Authenticate, validate, rate limit
    G->>P: Authorize/capture using token
    P-->>G: Processor response
    G->>A: Sensitive action audit event, no CHD
    G-->>C: Payment result, no raw card data
```

## 5. Data Handling Rules

- Never store CVV.
- Avoid storing PAN.
- Prefer tokenization for all reusable payment methods.
- Never log PAN, CVV, expiry date, or raw payment request bodies.
- Keep Redis, queues, DLQs, logs, metrics, and traces free of cardholder data.
- Never send cardholder data to Redis, queues, DLQs, logs, metrics, traces, analytics, support tools, or notification systems.
- Mask card numbers as `************1111` if the last four digits are needed for customer support or receipts.
- Encrypt sensitive data at rest.
- Use TLS for data in transit.
- Use input validation for all payment APIs.
- Treat sample payloads, fixtures, screenshots, and test logs as production-risk artifacts if they contain real cardholder data.

## 6. Logging & Masking Rules

Application logs must be useful for operations without exposing cardholder data.

Required rules:

- Do not log raw request bodies for payment endpoints.
- Do not log PAN, CVV, expiry date, track data, PIN data, authentication data, or processor secrets.
- Do not log full authorization headers, API keys, idempotency keys, session cookies, or bearer tokens.
- Use structured logs with explicit allowlisted fields.
- Redact unknown fields by default in payment request contexts.
- Store only masked card display values such as `************1111` where there is a legitimate business reason.
- Ensure exception handlers, validation errors, debug logs, HTTP middleware, and reverse proxies follow the same masking rules.
- Test masking rules with representative payloads before production release.

### Logging And Masking Flow

```mermaid
flowchart LR
    Request[Payment API Request] --> Classifier[Payload Classifier]
    Classifier -->|payment context| Allowlist[Allowlisted Log Fields]
    Classifier -->|sensitive candidate| Redactor[Redaction / Masking]
    Redactor --> SafeLog[Structured Safe Log]
    Allowlist --> SafeLog
    SafeLog --> Sink[Central Log Sink]

    Classifier -. reject .-> RawBody[Raw Body Logging]
    Redactor -. remove .-> PAN[PAN / CVV / Expiry / Secrets]

    classDef blocked fill:#fee2e2,stroke:#dc2626,color:#111827
    classDef safe fill:#ecfdf5,stroke:#059669,color:#111827
    class RawBody,PAN blocked
    class SafeLog,Sink safe
```

## 7. Storage Rules

Durable storage should contain only the minimum data needed for transaction processing, reconciliation, dispute support, and auditability.

Allowed by default:

- Internal transaction ID.
- Merchant/account ID.
- Processor name and processor transaction reference.
- Payment method token.
- Card brand and last four digits, when needed.
- Authorization status, amount, currency, and timestamps.
- Non-sensitive routing decisions and risk decision references.

Restricted or prohibited:

- CVV must never be stored.
- PAN should not be stored unless formally approved, encrypted, access-controlled, and included in PCI scope.
- Expiry date should not be stored unless there is a documented business need and approved masking/encryption handling.
- Raw payment request and response bodies should not be stored.
- Database backups must follow the same encryption, retention, and access rules as primary storage.

## 8. Redis / Queue / Event Rules

Redis, queues, event streams, and DLQs frequently become accidental storage systems. They must be designed as cardholder-data-free zones.

- Do not enqueue PAN, CVV, expiry date, track data, raw processor payloads, or raw payment request bodies.
- Publish only opaque IDs, payment tokens, status codes, and non-sensitive metadata.
- Keep Redis values, cache keys, message headers, DLQs, retry payloads, and event snapshots free of cardholder data.
- Apply TTLs to transient cache entries.
- Restrict Redis and queue network access to required services only.
- Encrypt queue/event transport where supported.
- Review failed message handling so rejected payment payloads are not copied into DLQs with sensitive fields.

### Queue And Event Safety Flow

```mermaid
flowchart TD
    Event[Payment Event Candidate] --> Scan{Contains PAN, CVV, expiry, raw body, or processor secret?}
    Scan -->|yes| Reject[Reject event and raise security signal]
    Scan -->|no| Reduce[Reduce to opaque IDs and non-sensitive metadata]
    Reduce --> Publish[Publish to queue / stream]
    Publish --> Consumer[Consumer uses ID lookup with least privilege]
    Publish -. failure with no CHD .-> DLQ[Dead-letter queue]

    classDef blocked fill:#fee2e2,stroke:#dc2626,color:#111827
    classDef safe fill:#ecfdf5,stroke:#059669,color:#111827
    class Reject blocked
    class Publish,Consumer,DLQ safe
```

## 9. API Security Checklist

- Require TLS for all external and service-to-service API traffic.
- Use strong authentication for merchants, services, and operators.
- Validate all input using explicit schemas.
- Reject unexpected fields on payment APIs where practical.
- Use rate limiting on payment APIs.
- Use idempotency keys for payment creation, capture, refund, and reversal endpoints.
- Protect against replay, duplicate submission, and request tampering.
- Use strict timeout and retry policies for processor calls.
- Return generic external errors without leaking processor secrets or internal routing details.
- Version APIs and document breaking changes.
- Apply secure CORS rules if browser clients interact with the gateway.

### Payment API Control Flow

```mermaid
sequenceDiagram
    participant C as Client
    participant G as API Gateway
    participant Auth as AuthN/AuthZ
    participant RL as Rate Limit
    participant V as Schema Validation
    participant R as Router
    participant P as Processor
    participant A as Audit Log

    C->>G: Tokenized payment request over TLS
    G->>Auth: Verify caller and permissions
    Auth-->>G: Authorized context
    G->>RL: Check merchant and endpoint limits
    RL-->>G: Allow
    G->>V: Validate schema and reject unexpected fields
    V-->>G: Valid tokenized request
    G->>R: Select approved processor route
    R->>P: Forward tokenized payment operation
    P-->>R: Payment result
    R-->>G: Normalized response
    G->>A: Audit sensitive action, no CHD
    G-->>C: Result without raw card data
```

## 10. Access Control Checklist

- Use least privilege access for all users, services, databases, queues, and cloud resources.
- Use MFA for administrative access.
- Separate production, staging, and local credentials.
- Avoid shared administrator accounts.
- Rotate secrets and revoke unused credentials.
- Restrict production data access to approved operational roles.
- Use audit logs for sensitive actions.
- Require approval and audit logging for sensitive actions such as refunds, manual captures, credential changes, routing changes, and emergency access.
- Review access periodically and remove stale permissions.

## 11. Infrastructure Checklist

- Separate payment components from non-payment components.
- Segment network access to databases, Redis, queues, and processor egress paths.
- Use secure configuration defaults.
- Disable public access to internal stores, queues, and observability tools.
- Use encryption at rest for databases, backups, object storage, and managed queues where available.
- Use vulnerability scanning for images, hosts, dependencies, and exposed services.
- Apply security patches on a defined cadence.
- Store secrets in a managed secret store, not in source code or container images.
- Restrict outbound access to approved payment processors and infrastructure dependencies.
- Maintain environment-specific configuration and change records.

### PCI Scope Boundary

```mermaid
flowchart TB
    subgraph CDE[PCI Scope / CDE Candidate]
        Gateway[PCI API Gateway]
        PaymentDB[(Payment Metadata DB)]
        Secrets[Secret Store / KMS]
        Admin[Admin Operations]
    end

    subgraph External[External PCI-Relevant Services]
        Processor[Payment Processor]
        TokenVault[Tokenization Service]
    end

    subgraph Out[Designed Out of CHD Scope]
        Web[Non-payment Web App]
        Redis[Redis / Cache]
        Queue[Queues / DLQs]
        Logs[Logs / Metrics / Traces]
        BI[BI / Analytics]
    end

    Web -->|token only over TLS| Gateway
    Gateway -->|TLS| Processor
    Gateway -->|token operations over TLS| TokenVault
    Gateway --> PaymentDB
    Gateway --> Secrets
    Admin --> Gateway
    Gateway -. no CHD .-> Redis
    Gateway -. no CHD .-> Queue
    Gateway -. no CHD .-> Logs
    PaymentDB -. sanitized exports only .-> BI
```

## 12. Secure Development Checklist

- Use dependency scanning.
- Use vulnerability scanning.
- Keep dependencies patched.
- Require code review for payment, authentication, authorization, routing, and logging changes.
- Add tests for input validation, masking, authorization, idempotency, and retry behavior.
- Use secure configuration defaults.
- Keep secrets out of Git history, test fixtures, and CI logs.
- Use synthetic test cards from payment processors, never real card data.
- Threat-model new payment flows before implementation.
- Document any change that affects PCI scope, cardholder data flow, logging, storage, or access control.

## 13. Observability & Audit Logging

Operational observability must not become a cardholder data store.

Metrics and traces:

- Use counters, durations, status codes, route names, provider names, and error classes.
- Do not include PAN, CVV, expiry date, raw request bodies, raw response bodies, authorization headers, or customer secrets.
- Avoid high-cardinality labels containing user input or merchant-provided identifiers unless explicitly approved.

Audit logs:

- Record sensitive actions such as authentication changes, credential rotation, routing rule changes, manual refund/capture actions, administrative login, permission changes, and emergency access.
- Include actor ID, action, target resource, timestamp, source address or device context, and result.
- Do not include cardholder data.
- Protect audit logs from unauthorized modification and deletion.
- Define retention based on legal, operational, and compliance requirements.

## 14. QSA Review Questions

Use these questions to prepare for PCI DSS v4.0.1 scoping and evidence discussions:

- Does this service receive, process, store, or transmit PAN?
- Can this service affect the security of systems that handle cardholder data?
- Where is cardholder data accepted, tokenized, transmitted, stored, masked, or discarded?
- What proves that CVV is never stored?
- What proves that PAN, CVV, expiry date, and raw payment request bodies are not logged?
- Which logs, traces, metrics, queues, caches, and DLQs have been tested for absence of cardholder data?
- Which components are in scope, connected to scope, or out of scope?
- How is network segmentation enforced and validated?
- How are secrets stored, rotated, and audited?
- Who has administrative access, and is MFA enforced?
- How are payment APIs rate-limited and monitored?
- How are dependencies and infrastructure scanned for vulnerabilities?
- What evidence exists for secure code review, change approval, and testing?

## 15. Out-of-Scope Components

Components can be considered out of PCI scope only after segmentation and data-flow validation.

Designed to remain out of cardholder data scope:

- Non-payment application pages that only handle payment tokens.
- Analytics and BI platforms receiving sanitized exports only.
- Customer support tools that show only masked card display values.
- Redis, queues, DLQs, logs, metrics, and traces, provided they are verified to contain no cardholder data.
- Notification services receiving only non-sensitive transaction status.

Out-of-scope status should be reviewed whenever data flow, infrastructure, access paths, or operational procedures change.

## 16. Local Development

Local development must use synthetic data only.

- Do not use real PAN, CVV, expiry dates, or customer payment data locally.
- Use payment processor test cards and sandbox credentials.
- Keep local logs free of raw payment payloads.
- Keep local `.env` files out of source control.
- Use least-privilege sandbox API keys.
- Prefer tokenized local test flows.
- Add project-specific setup, test, lint, and run commands here as implementation files are introduced.

Example local environment variables:

```env
APP_ENV=local
LOG_LEVEL=info
PAYMENT_PROVIDER_MODE=sandbox
PAYMENT_API_BASE_URL=https://sandbox.example-processor.invalid
TOKENIZATION_REQUIRED=true
PAN_STORAGE_ENABLED=false
RAW_PAYMENT_BODY_LOGGING=false
```

## 17. Security Notes

- This project does not claim PCI DSS compliance or certification.
- PCI DSS compliance depends on implementation details, deployment architecture, operational controls, evidence, policies, testing, and assessor review.
- The safest default is to keep raw cardholder data out of this service entirely.
- Any feature that introduces PAN handling must trigger a scope review before implementation.
- Any feature that introduces storage of PAN, expiry date, raw processor payloads, or payment request bodies requires formal approval and documented compensating controls where applicable.
- Incident response procedures should include investigation of logs, queues, DLQs, caches, metrics, and traces for accidental cardholder data exposure.

## 18. Future Improvements

- Add concrete endpoint documentation once APIs are implemented.
- Add data classification annotations for request and response schemas.
- Add automated tests proving sensitive fields are redacted from logs and errors.
- Add CI dependency scanning and container vulnerability scanning.
- Add infrastructure-as-code examples with network segmentation and private service access.
- Add threat models for authorization, capture, refund, tokenization, and provider failover flows.
- Add audit event schema and retention policy.
- Add evidence collection guidance for PCI DSS v4.0.1 control mapping.
- Add runbooks for key rotation, emergency access, incident response, and processor outage handling.
