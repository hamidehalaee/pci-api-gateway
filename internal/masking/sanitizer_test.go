package masking

import (
	"errors"
	"testing"

	"github.com/hamilton/pci-api-gateway/internal/audit/domain"
)

func TestSanitizeMasksPassword(t *testing.T) {
	got := sanitizeMap(t, map[string]any{"password": "secret"})
	if got["password"] != RedactedValue() {
		t.Fatalf("expected password to be redacted, got %v", got["password"])
	}
}

func TestSanitizeMasksAccessToken(t *testing.T) {
	got := sanitizeMap(t, map[string]any{"accessToken": "access-secret"})
	if got["accessToken"] != RedactedValue() {
		t.Fatalf("expected accessToken to be redacted, got %v", got["accessToken"])
	}
}

func TestSanitizeMasksRefreshToken(t *testing.T) {
	got := sanitizeMap(t, map[string]any{"refreshToken": "refresh-secret"})
	if got["refreshToken"] != RedactedValue() {
		t.Fatalf("expected refreshToken to be redacted, got %v", got["refreshToken"])
	}
}

func TestSanitizeMasksSecretKey(t *testing.T) {
	got := sanitizeMap(t, map[string]any{"secretKey": "sk_live_secret"})
	if got["secretKey"] != RedactedValue() {
		t.Fatalf("expected secretKey to be redacted, got %v", got["secretKey"])
	}
}

func TestSanitizeMasksNestedSensitiveFields(t *testing.T) {
	got := sanitizeMap(t, map[string]any{
		"profile": map[string]any{
			"authorization": "Bearer secret",
		},
	})
	profile := got["profile"].(map[string]any)
	if profile["authorization"] != RedactedValue() {
		t.Fatalf("expected nested authorization to be redacted, got %v", profile["authorization"])
	}
}

func TestSanitizeMasksSensitiveFieldsInsideArrays(t *testing.T) {
	got := sanitizeMap(t, map[string]any{
		"events": []any{
			map[string]any{"apiKey": "key-secret"},
		},
	})
	events := got["events"].([]any)
	event := events[0].(map[string]any)
	if event["apiKey"] != RedactedValue() {
		t.Fatalf("expected array apiKey to be redacted, got %v", event["apiKey"])
	}
}

func TestSanitizeMasksCardNumber(t *testing.T) {
	got := sanitizeMap(t, map[string]any{"cardNumber": "4111111111111111"})
	if got["cardNumber"] != "************1111" {
		t.Fatalf("expected card number mask, got %v", got["cardNumber"])
	}
}

func TestValidateRejectsCVV(t *testing.T) {
	s := NewSanitizer(nil)
	err := s.ValidateNoForbidden(map[string]any{"cvv": "123"})
	if !errors.Is(err, domain.ErrCVVDetected) {
		t.Fatalf("expected ErrCVVDetected, got %v", err)
	}
}

func TestValidateRejectsUnsafePAN(t *testing.T) {
	s := NewSanitizer(nil)
	err := s.ValidateNoForbidden(map[string]any{"note": "card 4111111111111111"})
	if !errors.Is(err, domain.ErrUnsafePANDetected) {
		t.Fatalf("expected ErrUnsafePANDetected, got %v", err)
	}
}

func TestValidateRejectsNumericPANByKeyName(t *testing.T) {
	s := NewSanitizer(nil)
	err := s.ValidateNoForbidden(map[string]any{"pan": int64(4111111111111111)})
	if !errors.Is(err, domain.ErrUnsafePANDetected) {
		t.Fatalf("expected ErrUnsafePANDetected, got %v", err)
	}
}

func TestValidateAcceptsMaskedCardNumber(t *testing.T) {
	s := NewSanitizer(nil)
	err := s.ValidateNoForbidden(map[string]any{"maskedCardNumber": "************1111"})
	if err != nil {
		t.Fatalf("expected masked card number to pass, got %v", err)
	}
}

func sanitizeMap(t *testing.T, value map[string]any) map[string]any {
	t.Helper()
	s := NewSanitizer(nil)
	got, err := s.SanitizeMap(value)
	if err != nil {
		t.Fatalf("sanitize failed: %v", err)
	}
	return got
}
