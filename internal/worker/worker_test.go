package worker

import (
	"context"
	"errors"
	"testing"

	"github.com/Aaryan-MK7/Nexus/internal/domain"
)

func TestStartAlwaysUnavailable(t *testing.T) {
	if err := Start(context.Background(), Config{ID: "dev"}); !errors.Is(err, domain.ErrNotImplemented) {
		t.Fatal(err)
	}
	if (Config{ID: "../bad"}).Validate() == nil {
		t.Fatal("invalid ID")
	}
}
