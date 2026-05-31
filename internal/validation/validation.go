package validation

import (
	"fmt"
	"strings"

	"github.com/hamilton/pci-api-gateway/internal/audit/domain"
)

func RequiredString(field, value string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("%w: %s is required", domain.ErrInvalidPayload, field)
	}
	return nil
}

func ValidateAction(action domain.Action) error {
	if !action.Valid() {
		return fmt.Errorf("%w: %s", domain.ErrInvalidAction, action)
	}
	return nil
}

func ValidateLimit(limit int) int {
	if limit <= 0 {
		return 100
	}
	if limit > 500 {
		return 500
	}
	return limit
}

func ValidateOffset(offset int) int {
	if offset < 0 {
		return 0
	}
	return offset
}
