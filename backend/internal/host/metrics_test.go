package host

import (
	"testing"

	"github.com/shirou/gopsutil/v4/cpu"
)

func TestCPURequiresTwoIncreasingSamples(t *testing.T) {
	before := cpu.TimesStat{User: 10, Idle: 40}
	after := cpu.TimesStat{User: 12, Idle: 46}
	if value, ok := utilization(before, after); !ok || value != 25 {
		t.Fatalf("want 25%%, got %v %v", value, ok)
	}
	if _, ok := utilization(after, before); ok {
		t.Fatal("accepted non-monotonic sample")
	}
}
