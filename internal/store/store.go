// Package store contains proposed authority contracts only. No in-memory store
// substitutes for durability, and the controller accepts no jobs.
package store

import (
	"context"
	"time"

	"github.com/Aaryan-MK7/Nexus/internal/domain"
)

type Placement struct {
	TaskID   string
	WorkerID string
	Fence    domain.Fence
	Expires  time.Time
}

// Authority must atomically validate capacity/session/task revision, allocate
// generation, reserve resources and commit the lease/outbox before returning.
// The concrete schema, submissions, result finalization and migrations remain
// deferred; this narrow interface is not a complete durable job-store design.
type Authority interface {
	CommitPlacement(context.Context, string, string, uint64) (Placement, error)
	Transition(context.Context, domain.Fence, domain.TaskStatus) error
}
