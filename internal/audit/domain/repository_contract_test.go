package domain

import (
	"reflect"
	"strings"
	"testing"
)

func TestRepositoryDoesNotExposeUpdateOrDelete(t *testing.T) {
	repoType := reflect.TypeOf((*Repository)(nil)).Elem()
	for i := 0; i < repoType.NumMethod(); i++ {
		name := strings.ToLower(repoType.Method(i).Name)
		if strings.Contains(name, "update") || strings.Contains(name, "delete") {
			t.Fatalf("repository exposes non-append-only method: %s", repoType.Method(i).Name)
		}
	}
}
