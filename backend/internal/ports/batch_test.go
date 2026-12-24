package ports

import (
	"context"
	"os"
	"testing"

	"github.com/shirou/gopsutil/v4/process"
)

func TestCandidatesKnowVersionedRuntimes(t *testing.T) {
	row := func(pid int32, name string) Listener {
		return Listener{PID: pid, Owner: &Owner{PID: pid, StartedAt: 1, Name: name}}
	}
	got := Candidates([]Listener{row(10, "node"), row(11, "python3.13"), row(12, "postgres")})
	if len(got["JavaScript"]) != 1 || len(got["Python"]) != 1 || len(got) != 2 {
		t.Fatalf("unexpected sweep targets: %+v", got)
	}
}

func TestFamilyListsTheParentFirst(t *testing.T) {
	ctx := context.Background()
	parent := int32(os.Getppid())
	start, err := (&process.Process{Pid: parent}).CreateTimeWithContext(ctx)
	if err != nil {
		t.Skip(err)
	}
	targets, err := Family(ctx, parent, start)
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) < 2 || targets[0].PID != parent {
		t.Fatalf("the supervisor must be stopped before its children: %+v", targets)
	}
}
