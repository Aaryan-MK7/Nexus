package domain

import (
	"strings"
	"testing"
)

func TestTaskArgumentBudgetCountsExecutableOnce(t *testing.T) {
	task := validTask()
	task.Executable = strings.Repeat("x", 4096)
	task.Args = []string{strings.Repeat("y", 64*1024-len(task.Executable))}
	if err := task.Validate(); err != nil {
		t.Fatalf("exact 64 KiB budget rejected: %v", err)
	}
	task.Args[0] += "z"
	if err := task.Validate(); err == nil {
		t.Fatal("argument budget overflow accepted")
	}
}
