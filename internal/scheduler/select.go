// Package scheduler provides pure candidate selection. It makes no reservation,
// dispatch, durability, or concurrent capacity guarantees.
package scheduler

import (
	"errors"
	"math/big"
	"time"

	"github.com/Aaryan-MK7/Nexus/internal/domain"
)

type Worker struct {
	ID              string
	Enrolled        bool
	SessionID       string
	ProtocolVersion uint32
	Draining        bool
	LastHeartbeat   time.Time
	OS              string
	Arch            string
	Executors       map[string]bool
	Labels          map[string]string
	Allocatable     domain.Resources
	Reserved        domain.Resources
	ActiveAttempts  int64
	MaxAttempts     int64
}

type Selection struct {
	WorkerID string
	Rejected map[string]string
}

func Select(task domain.TaskSpec, workers []Worker, now time.Time, maxHeartbeatAge time.Duration) (Selection, error) {
	result := Selection{Rejected: make(map[string]string)}
	if err := task.Validate(); err != nil {
		return result, err
	}
	if now.IsZero() || maxHeartbeatAge <= 0 || maxHeartbeatAge > time.Minute {
		return result, errors.New("explicit clock and heartbeat age within (0, 1m] required")
	}
	seen := make(map[string]bool)
	var best *big.Rat
	for _, worker := range workers {
		if domain.ValidateID(worker.ID) != nil || seen[worker.ID] {
			return Selection{}, errors.New("worker IDs must be valid and unique")
		}
		seen[worker.ID] = true
		reason := eligibility(task, worker, now, maxHeartbeatAge)
		if reason != "" {
			result.Rejected[worker.ID] = reason
			continue
		}
		pressure := new(big.Rat).SetFrac64(worker.Reserved.MilliCPU, worker.Allocatable.MilliCPU)
		memory := new(big.Rat).SetFrac64(worker.Reserved.MemoryBytes, worker.Allocatable.MemoryBytes)
		if memory.Cmp(pressure) > 0 {
			pressure = memory
		}
		if best == nil || pressure.Cmp(best) < 0 || (pressure.Cmp(best) == 0 && worker.ID < result.WorkerID) {
			best = pressure
			result.WorkerID = worker.ID
		}
	}
	if best == nil {
		return result, errors.New("no eligible worker")
	}
	return result, nil
}

func eligibility(task domain.TaskSpec, w Worker, now time.Time, maxAge time.Duration) string {
	switch {
	case !w.Enrolled || domain.ValidateID(w.SessionID) != nil || w.ProtocolVersion != 1:
		return "identity or protocol unavailable"
	case w.Draining:
		return "draining"
	case w.LastHeartbeat.IsZero() || now.Before(w.LastHeartbeat) || now.Sub(w.LastHeartbeat) > maxAge:
		return "heartbeat stale or invalid"
	case w.OS != task.OS || w.Arch != task.Arch || !w.Executors[task.Executor]:
		return "platform or executor mismatch"
	case w.ActiveAttempts < 0 || w.MaxAttempts <= 0 || w.ActiveAttempts >= w.MaxAttempts:
		return "attempt capacity unavailable"
	case !w.Allocatable.Fits(w.Reserved, task.Resources):
		return "resource capacity unavailable"
	}
	for key, value := range task.Labels {
		if actual, ok := w.Labels[key]; !ok || actual != value {
			return "required label mismatch"
		}
	}
	return ""
}
