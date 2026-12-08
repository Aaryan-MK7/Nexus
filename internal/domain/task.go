// Package domain defines in-memory value contracts, not durable task authority.
package domain

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"time"
)

var ErrNotImplemented = errors.New("not implemented in the development scaffold")

var identifier = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

func ValidateID(id string) error {
	if !identifier.MatchString(id) {
		return errors.New("ID must contain 1-128 ASCII letters, digits, dots, underscores or hyphens and start alphanumeric")
	}
	return nil
}

// Resources uses millicpu and bytes. No overcommit or negative accounting.
type Resources struct {
	MilliCPU       int64
	MemoryBytes    int64
	WorkspaceBytes int64
}

func (r Resources) Validate() error {
	if r.MilliCPU < 0 || r.MemoryBytes < 0 || r.WorkspaceBytes < 0 {
		return errors.New("resources must be nonnegative")
	}
	return nil
}

func (r Resources) ValidateRequest() error {
	if err := r.Validate(); err != nil {
		return err
	}
	if r.MilliCPU == 0 || r.MemoryBytes == 0 {
		return errors.New("CPU and memory must be positive")
	}
	return nil
}

func (r Resources) Add(other Resources) (Resources, error) {
	if err := r.Validate(); err != nil {
		return Resources{}, err
	}
	if err := other.Validate(); err != nil {
		return Resources{}, err
	}
	if r.MilliCPU > math.MaxInt64-other.MilliCPU ||
		r.MemoryBytes > math.MaxInt64-other.MemoryBytes ||
		r.WorkspaceBytes > math.MaxInt64-other.WorkspaceBytes {
		return Resources{}, errors.New("resource addition overflow")
	}
	return Resources{r.MilliCPU + other.MilliCPU, r.MemoryBytes + other.MemoryBytes, r.WorkspaceBytes + other.WorkspaceBytes}, nil
}

// Fits avoids addition so even boundary-sized valid values cannot overflow.
func (r Resources) Fits(reserved, request Resources) bool {
	if r.ValidateRequest() != nil || reserved.Validate() != nil || request.ValidateRequest() != nil {
		return false
	}
	return reserved.MilliCPU <= r.MilliCPU && request.MilliCPU <= r.MilliCPU-reserved.MilliCPU &&
		reserved.MemoryBytes <= r.MemoryBytes && request.MemoryBytes <= r.MemoryBytes-reserved.MemoryBytes &&
		reserved.WorkspaceBytes <= r.WorkspaceBytes && request.WorkspaceBytes <= r.WorkspaceBytes-reserved.WorkspaceBytes
}

type TaskSpec struct {
	ID          string
	Executable  string
	Args        []string
	Resources   Resources
	Timeout     time.Duration
	RetrySafe   bool
	MaxAttempts uint32
	OS          string
	Arch        string
	Executor    string
	Labels      map[string]string
}

func (s TaskSpec) Validate() error {
	if err := ValidateID(s.ID); err != nil {
		return fmt.Errorf("task: %w", err)
	}
	if s.Executable == "" || len(s.Executable) > 4096 || len(s.Args) > 256 {
		return errors.New("executable required (max 4096 bytes); at most 256 arguments")
	}
	total := 0
	for _, arg := range append([]string{s.Executable}, s.Args...) {
		for _, ch := range arg {
			if ch == 0 {
				return errors.New("executable and arguments must not contain NUL")
			}
		}
		total += len(arg)
	}
	if total > 64*1024 {
		return errors.New("executable and arguments exceed 64 KiB")
	}
	if err := s.Resources.ValidateRequest(); err != nil {
		return err
	}
	if s.Timeout <= 0 || s.Timeout > 24*time.Hour {
		return errors.New("timeout must be within (0, 24h]")
	}
	if s.MaxAttempts == 0 || s.MaxAttempts > 100 || (!s.RetrySafe && s.MaxAttempts != 1) {
		return errors.New("attempt budget must be 1-100; retries require explicit retry safety")
	}
	for _, value := range []string{s.OS, s.Arch, s.Executor} {
		if err := ValidateID(value); err != nil {
			return errors.New("OS, architecture and executor must be explicit valid identifiers")
		}
	}
	if len(s.Labels) > 64 {
		return errors.New("at most 64 required labels")
	}
	for key, value := range s.Labels {
		if ValidateID(key) != nil || len(value) > 256 {
			return errors.New("invalid required label")
		}
	}
	return nil
}

type State string

const (
	Queued     State = "QUEUED"
	Leased     State = "LEASED"
	Running    State = "RUNNING"
	RetryWait  State = "RETRY_WAIT"
	Unknown    State = "UNKNOWN"
	Cancelling State = "CANCELLING"
	Succeeded  State = "SUCCEEDED"
	Failed     State = "FAILED"
	Cancelled  State = "CANCELLED"
)

func (s State) Terminal() bool { return s == Succeeded || s == Failed || s == Cancelled }

// TaskStatus carries cancellation intent separately through uncertain outcomes.
// Transition validates only a local value; a future store must transact it and
// require stop confirmation before accepting a transition to Cancelled.
type TaskStatus struct {
	State                 State
	CancellationRequested bool
}

func (s TaskStatus) Transition(next State, authorizeUnknownRetry bool) (TaskStatus, error) {
	allowed := false
	switch s.State {
	case Queued:
		allowed = next == Leased || next == Cancelled
	case Leased:
		allowed = next == Running || next == RetryWait || next == Unknown || next == Failed || next == Cancelling
	case Running:
		allowed = next == Succeeded || next == RetryWait || next == Unknown || next == Failed || next == Cancelling
	case RetryWait:
		allowed = next == Queued || next == Cancelled
	case Unknown:
		allowed = next == Failed || (next == RetryWait && authorizeUnknownRetry) || (next == Cancelled && s.CancellationRequested)
	case Cancelling:
		allowed = next == Cancelled || next == Unknown
	}
	if s.CancellationRequested && (next == RetryWait || next == Queued || next == Leased || next == Running || next == Succeeded) {
		allowed = false
	}
	if !allowed {
		return s, fmt.Errorf("illegal task transition %s -> %s", s.State, next)
	}
	return TaskStatus{State: next, CancellationRequested: s.CancellationRequested || next == Cancelling || next == Cancelled}, nil
}

func (s TaskSpec) CanRetry(status TaskStatus, attempts uint32, authorizeUnknownRetry bool) bool {
	return s.Validate() == nil && s.RetrySafe && attempts > 0 && attempts < s.MaxAttempts &&
		!status.CancellationRequested && (status.State == Leased || status.State == Running ||
		(status.State == Unknown && authorizeUnknownRetry))
}
