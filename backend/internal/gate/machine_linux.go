package gate

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/mem"
)

func readMachine() Machine {
	m := Machine{Threads: runtime.NumCPU()}
	if memory, err := mem.VirtualMemory(); err == nil {
		m.RAM = memory.Total
	}
	if home, err := os.UserHomeDir(); err == nil {
		mounts, _ := os.ReadFile("/proc/self/mountinfo")
		m.HardDisk = spins(deviceOf(string(mounts), home))
	}
	return m
}

// deviceOf finds the device a folder is on. The device number of a file does not
// tell, because btrfs invents its own.
func deviceOf(mounts, folder string) string {
	device, longest := "", 0
	for line := range strings.Lines(mounts) {
		before, after, _ := strings.Cut(line, " - ")
		fields, source := strings.Fields(before), strings.Fields(after)
		if len(fields) < 5 || len(source) < 2 {
			continue
		}
		point := fields[4]
		inside := folder == point || strings.HasPrefix(folder, strings.TrimSuffix(point, "/")+"/")
		if inside && len(point) >= longest {
			device, longest = source[1], len(point)
		}
	}
	return device
}

func spins(device string) bool {
	device, err := filepath.EvalSymlinks(device)
	if err != nil {
		return false
	}
	block, err := filepath.EvalSymlinks("/sys/class/block/" + filepath.Base(device))
	if err != nil {
		return false
	}
	// A partition has no queue of its own, its disk one level up has.
	for _, folder := range []string{block, filepath.Dir(block)} {
		if raw, err := os.ReadFile(filepath.Join(folder, "queue/rotational")); err == nil {
			return strings.TrimSpace(string(raw)) == "1"
		}
	}
	return false
}

// diskStall reads how much of the last ten seconds something waited for the disk,
// and for how long in all since the machine started.
func diskStall() (percent float64, total time.Duration) {
	raw, _ := os.ReadFile("/proc/pressure/io")
	var minute, minutes float64
	var micros int64
	_, _ = fmt.Sscanf(string(raw), "some avg10=%f avg60=%f avg300=%f total=%d", &percent, &minute, &minutes, &micros)
	return percent, time.Duration(micros) * time.Microsecond
}

func readNow() reading {
	var now reading
	if memory, err := mem.VirtualMemory(); err == nil {
		now.available = memory.Available
	}
	now.diskWait, _ = diskStall()
	return now
}
