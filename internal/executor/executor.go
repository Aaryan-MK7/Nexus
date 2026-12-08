// Package executor defines a future enforceable executor boundary. No process
// launcher or successful fallback implementation exists.
package executor

import (
	"context"

	"github.com/Aaryan-MK7/Nexus/internal/domain"
)

type Attempt interface {
	Stop(context.Context) error
	Wait(context.Context) (Result, error)
}

type Result struct {
	ExitCode int
}

type Executor interface {
	Start(context.Context, domain.TaskSpec, domain.Lease) (Attempt, error)
}
