package host

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/shirou/gopsutil/v4/process"
)

// Footprint is the memory a process holds, with what was moved to swap. Linux
// divides shared memory among the processes that use it. Elsewhere, and for another
// user's process, only the resident size can be read, so a sum of those is an
// estimate.
func Footprint(ctx context.Context, proc *process.Process) (memory, swap uint64, estimated bool) {
	rollup, err := os.ReadFile(fmt.Sprintf("/proc/%d/smaps_rollup", proc.Pid))
	if err != nil {
		if usage, err := proc.MemoryInfoWithContext(ctx); err == nil {
			memory = usage.RSS
		}
		return memory, 0, memory > 0
	}
	for line := range strings.Lines(string(rollup)) {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != "Pss:" && fields[0] != "SwapPss:" {
			continue
		}
		kib, _ := strconv.ParseUint(fields[1], 10, 64)
		memory += kib * 1024
		if fields[0] == "SwapPss:" {
			swap = kib * 1024
		}
	}
	return memory, swap, false
}
