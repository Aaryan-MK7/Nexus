package domain

import (
	"math"
	"strings"
	"testing"
	"time"
)

func validTask() TaskSpec {
	return TaskSpec{ID: "task-1", Executable: "approved-tool", Resources: Resources{1, 1, 0},
		Timeout: time.Minute, MaxAttempts: 1, OS: "linux", Arch: "amd64", Executor: "bounded-process"}
}

func TestTaskValidation(t *testing.T) {
	if err := validTask().Validate(); err != nil {
		t.Fatal(err)
	}
	cases := map[string]func(*TaskSpec){
		"id":           func(s *TaskSpec) { s.ID = "../task" },
		"executable":   func(s *TaskSpec) { s.Executable = "" },
		"nul":          func(s *TaskSpec) { s.Args = []string{"x\x00y"} },
		"arguments":    func(s *TaskSpec) { s.Args = make([]string, 257) },
		"bytes":        func(s *TaskSpec) { s.Args = []string{strings.Repeat("a", 65536)} },
		"negative":     func(s *TaskSpec) { s.Resources.MemoryBytes = -1 },
		"zero":         func(s *TaskSpec) { s.Resources.MilliCPU = 0 },
		"timeout":      func(s *TaskSpec) { s.Timeout = 0 },
		"long timeout": func(s *TaskSpec) { s.Timeout = 25 * time.Hour },
		"budget":       func(s *TaskSpec) { s.MaxAttempts = 0 },
		"unsafe retry": func(s *TaskSpec) { s.MaxAttempts = 2 },
		"platform":     func(s *TaskSpec) { s.OS = "" },
		"labels":       func(s *TaskSpec) { s.Labels = map[string]string{"bad/key": "x"} },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			s := validTask()
			mutate(&s)
			if s.Validate() == nil {
				t.Fatal("accepted invalid specification")
			}
		})
	}
}

func TestResourceBounds(t *testing.T) {
	max := Resources{math.MaxInt64, math.MaxInt64, math.MaxInt64}
	one := Resources{1, 1, 1}
	if _, err := max.Add(one); err == nil {
		t.Fatal("overflow accepted")
	}
	if _, err := one.Add(Resources{-1, 0, 0}); err == nil {
		t.Fatal("negative accepted")
	}
	if got, err := one.Add(one); err != nil || got != (Resources{2, 2, 2}) {
		t.Fatalf("%+v %v", got, err)
	}
	if max.Fits(one, max) || !max.Fits(Resources{}, max) {
		t.Fatal("overflow-safe fit failed")
	}
	if one.Fits(Resources{2, 0, 0}, one) || one.Fits(Resources{}, Resources{-1, 1, 0}) {
		t.Fatal("invalid fit")
	}
	if (Resources{10, 10, 0}).Fits(Resources{}, Resources{1, 1, 1}) {
		t.Fatal("workspace ignored")
	}
}

func TestStateTransitions(t *testing.T) {
	states := []State{Queued, Leased, Running, RetryWait, Unknown, Cancelling, Succeeded, Failed, Cancelled, "INVALID"}
	legal := map[State]map[State]bool{
		Queued:     {Leased: true, Cancelled: true},
		Leased:     {Running: true, RetryWait: true, Unknown: true, Failed: true, Cancelling: true},
		Running:    {Succeeded: true, RetryWait: true, Unknown: true, Failed: true, Cancelling: true},
		RetryWait:  {Queued: true, Cancelled: true},
		Unknown:    {Failed: true},
		Cancelling: {Cancelled: true, Unknown: true},
	}
	for _, from := range states {
		for _, to := range states {
			_, err := (TaskStatus{State: from}).Transition(to, false)
			if (err == nil) != legal[from][to] {
				t.Fatalf("%s -> %s: %v", from, to, err)
			}
		}
	}
	if _, err := (TaskStatus{State: Unknown}).Transition(RetryWait, true); err != nil {
		t.Fatal(err)
	}
	status, err := (TaskStatus{State: Running}).Transition(Cancelling, false)
	if err != nil || !status.CancellationRequested {
		t.Fatal("cancellation intent lost")
	}
	status, err = status.Transition(Unknown, false)
	if err != nil || !status.CancellationRequested {
		t.Fatal("uncertainty lost cancellation intent")
	}
	if _, err := status.Transition(RetryWait, true); err == nil {
		t.Fatal("cancelled intent retried")
	}
	if _, err := status.Transition(Cancelled, false); err != nil {
		t.Fatal(err)
	}
}

func TestRetryRequiresExplicitSafetyBudgetAndIntent(t *testing.T) {
	task := validTask()
	task.RetrySafe, task.MaxAttempts = true, 2
	if task.CanRetry(TaskStatus{State: Unknown}, 1, false) {
		t.Fatal("unknown retried without permission")
	}
	if !task.CanRetry(TaskStatus{State: Unknown}, 1, true) {
		t.Fatal("authorized retry rejected")
	}
	for _, state := range []State{Succeeded, Failed, Cancelled, Queued, Cancelling} {
		if task.CanRetry(TaskStatus{State: state}, 1, true) {
			t.Fatalf("retry from %s", state)
		}
	}
	if task.CanRetry(TaskStatus{State: Unknown, CancellationRequested: true}, 1, true) ||
		task.CanRetry(TaskStatus{State: Running}, 2, true) || task.CanRetry(TaskStatus{State: Running}, 0, true) {
		t.Fatal("retry guard bypass")
	}
}

func TestLeaseAndFence(t *testing.T) {
	now := time.Now()
	f := Fence{ControllerEpoch: 1, TaskID: "task", Generation: 2, WorkerSessionID: "session"}
	lease := Lease{Fence: f, RequestID: "request", RequestSent: now, Duration: 10 * time.Second}
	if err := lease.Check(f, "request", now.Add(9*time.Second)); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*Lease){
		"epoch":      func(l *Lease) { l.Fence.ControllerEpoch++ },
		"generation": func(l *Lease) { l.Fence.Generation++ },
		"session":    func(l *Lease) { l.Fence.WorkerSessionID = "old" },
		"task":       func(l *Lease) { l.Fence.TaskID = "other" },
		"zero":       func(l *Lease) { l.Fence.Generation = 0 },
		"duration":   func(l *Lease) { l.Duration = MaxLeaseDuration + 1 },
		"negative":   func(l *Lease) { l.Duration = -1 },
		"request":    func(l *Lease) { l.RequestID = "other" },
		"time":       func(l *Lease) { l.RequestSent = time.Time{} },
	} {
		t.Run(name, func(t *testing.T) {
			l := lease
			mutate(&l)
			if l.Check(f, "request", now) == nil {
				t.Fatal("invalid lease accepted")
			}
		})
	}
	if lease.Check(f, "request", now.Add(10*time.Second)) == nil {
		t.Fatal("expiry inclusive")
	}
	if lease.Check(f, "request", now.Add(-time.Second)) == nil {
		t.Fatal("clock before request accepted")
	}
}
