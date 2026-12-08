package scheduler

import (
	"math"
	"testing"
	"time"

	"github.com/Aaryan-MK7/Nexus/internal/domain"
)

func fixture(now time.Time) (domain.TaskSpec, Worker) {
	task := domain.TaskSpec{ID: "task", Executable: "tool", Resources: domain.Resources{MilliCPU: 1, MemoryBytes: 1},
		Timeout: time.Minute, MaxAttempts: 1, OS: "linux", Arch: "amd64", Executor: "bounded-process", Labels: map[string]string{"pool": "dev"}}
	w := Worker{ID: "worker", Enrolled: true, SessionID: "session", ProtocolVersion: 1,
		LastHeartbeat: now, OS: "linux", Arch: "amd64", Executors: map[string]bool{"bounded-process": true},
		Labels: map[string]string{"pool": "dev"}, Allocatable: domain.Resources{MilliCPU: 1000, MemoryBytes: 1000}, MaxAttempts: 10}
	return task, w
}

func TestDeterministicNormalizedPressure(t *testing.T) {
	now := time.Now()
	task, a := fixture(now)
	a.ID = "a"
	b := a
	b.ID = "b"
	// Raw memory reservations are larger on b; its normalized pressure is lower.
	a.Reserved = domain.Resources{MilliCPU: 500, MemoryBytes: 100}
	b.Allocatable = domain.Resources{MilliCPU: 10000, MemoryBytes: 10000}
	b.Reserved = domain.Resources{MilliCPU: 1000, MemoryBytes: 2000}
	for _, candidates := range [][]Worker{{a, b}, {b, a}} {
		got, err := Select(task, candidates, now, 15*time.Second)
		if err != nil || got.WorkerID != "b" {
			t.Fatalf("%+v %v", got, err)
		}
	}
	b = a
	b.ID = "b"
	got, err := Select(task, []Worker{b, a}, now, 15*time.Second)
	if err != nil || got.WorkerID != "a" {
		t.Fatalf("tie: %+v %v", got, err)
	}
	// Large integer ratios must not overflow or collapse to float equality.
	a.Allocatable = domain.Resources{MilliCPU: math.MaxInt64, MemoryBytes: math.MaxInt64}
	a.Reserved = domain.Resources{MilliCPU: math.MaxInt64 - 2, MemoryBytes: 0}
	b = a
	b.ID = "b"
	b.Reserved.MilliCPU--
	got, err = Select(task, []Worker{a, b}, now, time.Second)
	if err != nil || got.WorkerID != "b" {
		t.Fatalf("large fractions: %+v %v", got, err)
	}
}

func TestEligibility(t *testing.T) {
	now := time.Now()
	for name, mutate := range map[string]func(*Worker){
		"unenrolled":     func(w *Worker) { w.Enrolled = false },
		"session":        func(w *Worker) { w.SessionID = "" },
		"protocol":       func(w *Worker) { w.ProtocolVersion = 2 },
		"draining":       func(w *Worker) { w.Draining = true },
		"stale":          func(w *Worker) { w.LastHeartbeat = now.Add(-16 * time.Second) },
		"future":         func(w *Worker) { w.LastHeartbeat = now.Add(time.Second) },
		"platform":       func(w *Worker) { w.OS = "darwin" },
		"executor":       func(w *Worker) { w.Executors = nil },
		"labels":         func(w *Worker) { w.Labels = nil },
		"full":           func(w *Worker) { w.ActiveAttempts = w.MaxAttempts },
		"negative":       func(w *Worker) { w.Reserved.MemoryBytes = -1 },
		"oversubscribed": func(w *Worker) { w.Reserved.MemoryBytes = 1001 },
		"zero CPU":       func(w *Worker) { w.Allocatable.MilliCPU = 0 },
	} {
		t.Run(name, func(t *testing.T) {
			task, w := fixture(now)
			mutate(&w)
			got, err := Select(task, []Worker{w}, now, 15*time.Second)
			if err == nil || got.WorkerID != "" || got.Rejected[w.ID] == "" {
				t.Fatalf("%+v %v", got, err)
			}
		})
	}
	task, w := fixture(now)
	if _, err := Select(task, []Worker{w, w}, now, time.Second); err == nil {
		t.Fatal("duplicate IDs")
	}
	if _, err := Select(task, []Worker{w}, now, 0); err == nil {
		t.Fatal("unbounded freshness")
	}
	task.Timeout = 0
	if _, err := Select(task, []Worker{w}, now, time.Second); err == nil {
		t.Fatal("invalid task")
	}
}
