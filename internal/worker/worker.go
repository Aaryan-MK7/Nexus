// Package worker validates local development configuration; it never enrolls,
// advertises capabilities, accepts tasks, or starts child processes.
package worker

import (
	"context"
	"fmt"

	"github.com/Aaryan-MK7/Nexus/internal/domain"
)

type Config struct {
	ID string `json:"id"`
}

func (c Config) Validate() error { return domain.ValidateID(c.ID) }

func Start(_ context.Context, c Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	return fmt.Errorf("worker start: %w; enrollment, leases and bounded execution are unavailable", domain.ErrNotImplemented)
}
