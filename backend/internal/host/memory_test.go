package host

import (
	"context"
	"os"
	"runtime"
	"testing"

	"github.com/shirou/gopsutil/v4/process"
)

func TestFootprintOfThisProcess(t *testing.T) {
	memory, swap, estimated := Footprint(context.Background(), &process.Process{Pid: int32(os.Getpid())})
	if memory < 1<<20 || swap > memory {
		t.Errorf("memory %d, swap %d", memory, swap)
	}
	if estimated != (runtime.GOOS != "linux") {
		t.Errorf("estimated is %t on %s", estimated, runtime.GOOS)
	}
}
