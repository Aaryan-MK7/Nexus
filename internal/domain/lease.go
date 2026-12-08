package domain

import (
	"errors"
	"time"
)

// Fence must exactly match current durable authority, not just its generation.
type Fence struct {
	ControllerEpoch uint64
	TaskID          string
	Generation      uint64
	WorkerSessionID string
}

func (f Fence) Validate() error {
	if f.ControllerEpoch == 0 || f.Generation == 0 || ValidateID(f.TaskID) != nil || ValidateID(f.WorkerSessionID) != nil {
		return errors.New("fence requires nonzero epoch/generation and valid task/session IDs")
	}
	return nil
}

func (f Fence) Check(current Fence) error {
	if f.Validate() != nil || current.Validate() != nil {
		return errors.New("invalid fencing tuple")
	}
	if f != current {
		return errors.New("stale fencing tuple")
	}
	return nil
}

const MaxLeaseDuration = 30 * time.Second

// Lease is a worker-local budget anchored to the initiating request's send
// instant, never grant receipt. It is not a persistent or cross-host clock.
// Callers must preserve Go's monotonic time component and must never construct
// a local lease budget from an untrusted or serialized wall-clock timestamp.
type Lease struct {
	Fence       Fence
	RequestID   string
	RequestSent time.Time
	Duration    time.Duration
}

func (l Lease) Check(current Fence, requestID string, now time.Time) error {
	if err := l.Fence.Check(current); err != nil {
		return err
	}
	if ValidateID(l.RequestID) != nil || requestID != l.RequestID {
		return errors.New("lease request does not match")
	}
	if l.RequestSent.IsZero() || now.Before(l.RequestSent) || l.Duration <= 0 || l.Duration > MaxLeaseDuration {
		return errors.New("invalid lease budget")
	}
	if now.Sub(l.RequestSent) >= l.Duration {
		return errors.New("lease expired")
	}
	return nil
}
