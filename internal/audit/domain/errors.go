package domain

import "errors"

var (
	ErrCVVDetected             = errors.New("cvv or cvc detected")
	ErrUnsafePANDetected       = errors.New("unsafe pan detected")
	ErrInvalidAction           = errors.New("invalid audit action")
	ErrInvalidPayload          = errors.New("invalid audit payload")
	ErrDuplicateIdempotencyKey = errors.New("duplicate idempotency key")
	ErrAuditEventNotFound      = errors.New("audit event not found")
	ErrMessagePublishFailed    = errors.New("message publish failed")
	ErrRateLimitExceeded       = errors.New("rate limit exceeded")
)
