package host

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/disk"
)

// Drive is one physical disk over the last interval. A nil field is something
// this system does not report.
type Drive struct {
	Name        string   `json:"name"`
	Read        float64  `json:"read"`        // bytes per second
	Write       float64  `json:"write"`       // bytes per second
	Active      *float64 `json:"active"`      // percent of the time with a request in flight
	Latency     *float64 `json:"latency"`     // milliseconds per request
	Temperature *float64 `json:"temperature"` // °C
}

// DriveMeter turns the counters the system keeps since boot into rates.
type DriveMeter struct {
	at       time.Time
	counters map[string]disk.IOCountersStat
	stalled  time.Duration
}

// Read returns the drives, and the percent of the time at least one task was
// stuck waiting for storage (Linux only). The first call has nothing to compare
// with and returns neither.
func (m *DriveMeter) Read(ctx context.Context) ([]Drive, *float64) {
	now := time.Now()
	counters, err := disk.IOCountersWithContext(ctx)
	if err != nil {
		counters = nil
	}
	stalled, stallKnown := ioStall("/proc/pressure/io")
	elapsed := now.Sub(m.at)
	drives := []Drive{}
	var waiting *float64
	if !m.at.IsZero() && elapsed > 0 {
		for name, after := range counters {
			before, seen := m.counters[name]
			if !seen || !physical(name) {
				continue
			}
			if drive, ok := activity(before, after, elapsed, runtime.GOOS); ok {
				drive.Temperature = temperature("/sys/block/"+name, before == after)
				drives = append(drives, drive)
			}
		}
		slices.SortFunc(drives, func(a, b Drive) int { return strings.Compare(a.Name, b.Name) })
		if stallKnown && m.stalled > 0 && stalled >= m.stalled {
			waiting = percent(stalled-m.stalled, elapsed)
		}
	}
	m.at, m.counters, m.stalled = now, counters, stalled
	return drives, waiting
}

func percent(part, whole time.Duration) *float64 {
	value := min(100*float64(part)/float64(whole), 100)
	return &value
}

// activity reports false when a counter went backwards, as it does when a drive
// is replaced by another under the same name.
func activity(before, after disk.IOCountersStat, elapsed time.Duration, system string) (Drive, bool) {
	if after.ReadBytes < before.ReadBytes || after.WriteBytes < before.WriteBytes ||
		after.ReadCount < before.ReadCount || after.WriteCount < before.WriteCount ||
		after.ReadTime < before.ReadTime || after.WriteTime < before.WriteTime {
		return Drive{}, false
	}
	drive := Drive{
		Name:  after.Name,
		Read:  float64(after.ReadBytes-before.ReadBytes) / elapsed.Seconds(),
		Write: float64(after.WriteBytes-before.WriteBytes) / elapsed.Seconds(),
	}
	// gopsutil reports whole seconds on Windows, too coarse for a request.
	requests := after.ReadCount - before.ReadCount + after.WriteCount - before.WriteCount
	if system != "windows" && requests > 0 {
		value := float64(after.ReadTime-before.ReadTime+after.WriteTime-before.WriteTime) / float64(requests)
		drive.Latency = &value
	}
	// On macOS IoTime is the read and write times added up, not time in use.
	if system == "linux" && after.IoTime >= before.IoTime {
		drive.Active = percent(time.Duration(after.IoTime-before.IoTime)*time.Millisecond, elapsed)
	}
	return drive, true
}

// physical leaves out partitions, zram and device-mapper volumes on Linux:
// their traffic is either counted again on the disk or never reaches one.
// Elsewhere gopsutil lists whole drives already.
func physical(name string) bool {
	if runtime.GOOS != "linux" {
		return true
	}
	_, err := os.Stat("/sys/block/" + name + "/device")
	return err == nil
}

// temperature reads the drive's own sensor on Linux. Asking a sleeping hard
// disk can keep it awake, so an idle one is left alone.
func temperature(block string, idle bool) *float64 {
	if spins, _ := os.ReadFile(block + "/queue/rotational"); idle && strings.TrimSpace(string(spins)) == "1" {
		return nil
	}
	for _, pattern := range []string{"/device/hwmon*/temp1_input", "/device/hwmon/hwmon*/temp1_input"} {
		paths, _ := filepath.Glob(block + pattern)
		for _, path := range paths {
			raw, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			if value, err := strconv.ParseFloat(strings.TrimSpace(string(raw)), 64); err == nil {
				value /= 1000
				return &value
			}
		}
	}
	return nil
}

// ioStall reads how long at least one task has waited for storage since boot.
func ioStall(path string) (time.Duration, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	line, _, _ := strings.Cut(string(raw), "\n")
	_, total, found := strings.Cut(line, "total=")
	micros, err := strconv.ParseInt(total, 10, 64)
	return time.Duration(micros) * time.Microsecond, strings.HasPrefix(line, "some ") && found && err == nil
}
