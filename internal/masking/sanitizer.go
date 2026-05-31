package masking

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/hamilton/pci-api-gateway/internal/audit/domain"
)

const redactedValue = "[REDACTED]"

var maskedCardPattern = regexp.MustCompile(`^\*{12}\d{4}$`)

type Sanitizer struct {
	cvvFields     map[string]struct{}
	panFields     map[string]struct{}
	redactFields  map[string]struct{}
	sensitiveKeys map[string]struct{}
}

func NewSanitizer(extraSensitiveFields []string) *Sanitizer {
	s := &Sanitizer{
		cvvFields: map[string]struct{}{
			"cvv":              {},
			"cvc":              {},
			"cardsecuritycode": {},
		},
		panFields: map[string]struct{}{
			"cardnumber":           {},
			"pan":                  {},
			"primaryaccountnumber": {},
		},
		redactFields: map[string]struct{}{
			"password":      {},
			"accesstoken":   {},
			"refreshtoken":  {},
			"token":         {},
			"secretkey":     {},
			"apikey":        {},
			"authorization": {},
			"bearertoken":   {},
			"ssn":           {},
			"taxid":         {},
			"nationalid":    {},
			"dateofbirth":   {},
		},
		sensitiveKeys: map[string]struct{}{},
	}

	for k := range s.cvvFields {
		s.sensitiveKeys[k] = struct{}{}
	}
	for k := range s.panFields {
		s.sensitiveKeys[k] = struct{}{}
	}
	for k := range s.redactFields {
		s.sensitiveKeys[k] = struct{}{}
	}
	for _, field := range extraSensitiveFields {
		n := normalizeKey(field)
		if n != "" {
			s.redactFields[n] = struct{}{}
			s.sensitiveKeys[n] = struct{}{}
		}
	}

	return s
}

func (s *Sanitizer) Sanitize(value any) (any, error) {
	return s.sanitizeValue("", value)
}

func (s *Sanitizer) SanitizeMap(value map[string]any) (map[string]any, error) {
	if value == nil {
		return nil, nil
	}
	sanitized, err := s.Sanitize(value)
	if err != nil {
		return nil, err
	}
	out, ok := sanitized.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: expected object", domain.ErrInvalidPayload)
	}
	return out, nil
}

func (s *Sanitizer) ValidateNoForbidden(value any) error {
	return s.validateValue("", value)
}

func (s *Sanitizer) SanitizeChangedFields(fields []string) ([]string, error) {
	out := make([]string, 0, len(fields))
	for _, field := range fields {
		n := normalizeKey(field)
		if _, ok := s.cvvFields[n]; ok {
			return nil, domain.ErrCVVDetected
		}
		if _, ok := s.panFields[n]; ok {
			return nil, domain.ErrUnsafePANDetected
		}
		if _, ok := s.redactFields[n]; ok {
			out = append(out, "[REDACTED_FIELD]")
			continue
		}
		if ContainsUnsafePAN(field) {
			return nil, domain.ErrUnsafePANDetected
		}
		out = append(out, field)
	}
	return out, nil
}

func (s *Sanitizer) sanitizeValue(key string, value any) (any, error) {
	normalized := normalizeKey(key)
	if _, ok := s.cvvFields[normalized]; ok {
		return nil, domain.ErrCVVDetected
	}
	if _, ok := s.redactFields[normalized]; ok {
		return redactedValue, nil
	}

	switch v := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for childKey, childValue := range v {
			sanitized, err := s.sanitizeValue(childKey, childValue)
			if err != nil {
				return nil, err
			}
			out[childKey] = sanitized
		}
		return out, nil
	case []any:
		out := make([]any, 0, len(v))
		for _, childValue := range v {
			sanitized, err := s.sanitizeValue("", childValue)
			if err != nil {
				return nil, err
			}
			out = append(out, sanitized)
		}
		return out, nil
	case string:
		if _, ok := s.panFields[normalized]; ok && IsPAN(v) {
			return MaskPAN(v), nil
		}
		return v, nil
	case json.Number:
		if _, ok := s.panFields[normalized]; ok && IsPAN(v.String()) {
			return MaskPAN(v.String()), nil
		}
		return v, nil
	default:
		if candidate := numericPANCandidate(value); candidate != "" {
			if _, ok := s.panFields[normalized]; ok && IsPAN(candidate) {
				return MaskPAN(candidate), nil
			}
		}
		return value, nil
	}
}

func (s *Sanitizer) validateValue(key string, value any) error {
	normalized := normalizeKey(key)
	if _, ok := s.cvvFields[normalized]; ok {
		return domain.ErrCVVDetected
	}

	switch v := value.(type) {
	case map[string]any:
		for childKey, childValue := range v {
			if err := s.validateValue(childKey, childValue); err != nil {
				return err
			}
		}
	case []any:
		for _, childValue := range v {
			if err := s.validateValue("", childValue); err != nil {
				return err
			}
		}
	case string:
		if _, ok := s.panFields[normalized]; ok {
			if IsMaskedCardNumber(v) {
				return nil
			}
			if IsPAN(v) {
				return domain.ErrUnsafePANDetected
			}
		}
		if ContainsUnsafePAN(v) {
			return domain.ErrUnsafePANDetected
		}
	case json.Number:
		if _, ok := s.panFields[normalized]; ok && IsPAN(v.String()) {
			return domain.ErrUnsafePANDetected
		}
	default:
		if candidate := numericPANCandidate(value); candidate != "" {
			if _, ok := s.panFields[normalized]; ok && IsPAN(candidate) {
				return domain.ErrUnsafePANDetected
			}
		}
	}

	return nil
}

func IsMaskedCardNumber(value string) bool {
	return maskedCardPattern.MatchString(value)
}

func ContainsUnsafePAN(value string) bool {
	for _, candidate := range digitCandidates(value) {
		if IsPAN(candidate) {
			return true
		}
	}
	return false
}

func IsPAN(value string) bool {
	digits := onlyDigits(value)
	if len(digits) < 13 || len(digits) > 19 {
		return false
	}
	return luhnValid(digits)
}

func MaskPAN(value string) string {
	digits := onlyDigits(value)
	if len(digits) < 4 {
		return "************"
	}
	return "************" + digits[len(digits)-4:]
}

func RedactedValue() string {
	return redactedValue
}

func normalizeKey(key string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(key) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

func onlyDigits(value string) string {
	var b strings.Builder
	for _, r := range value {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func numericPANCandidate(value any) string {
	switch v := value.(type) {
	case int:
		return strconv.Itoa(v)
	case int8:
		return strconv.FormatInt(int64(v), 10)
	case int16:
		return strconv.FormatInt(int64(v), 10)
	case int32:
		return strconv.FormatInt(int64(v), 10)
	case int64:
		return strconv.FormatInt(v, 10)
	case uint:
		return strconv.FormatUint(uint64(v), 10)
	case uint8:
		return strconv.FormatUint(uint64(v), 10)
	case uint16:
		return strconv.FormatUint(uint64(v), 10)
	case uint32:
		return strconv.FormatUint(uint64(v), 10)
	case uint64:
		return strconv.FormatUint(v, 10)
	case float32:
		f := float64(v)
		if math.Trunc(f) != f {
			return ""
		}
		return strconv.FormatFloat(f, 'f', 0, 32)
	case float64:
		if math.Trunc(v) != v {
			return ""
		}
		return strconv.FormatFloat(v, 'f', 0, 64)
	default:
		return ""
	}
}

func digitCandidates(value string) []string {
	var candidates []string
	var b strings.Builder

	flush := func() {
		if b.Len() >= 13 && b.Len() <= 19 {
			candidates = append(candidates, b.String())
		}
		b.Reset()
	}

	for _, r := range value {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
			if b.Len() > 19 {
				flush()
			}
			continue
		}
		flush()
	}
	flush()

	return candidates
}

func luhnValid(digits string) bool {
	sum := 0
	double := false

	for i := len(digits) - 1; i >= 0; i-- {
		n := int(digits[i] - '0')
		if double {
			n *= 2
			if n > 9 {
				n -= 9
			}
		}
		sum += n
		double = !double
	}

	return sum%10 == 0
}
