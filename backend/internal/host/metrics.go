package host

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/mem"
)

type Usage struct {
	Used  uint64 `json:"used"`
	Total uint64 `json:"total"`
}

type Sample struct {
	At       time.Time `json:"at"`
	CPU      *float64  `json:"cpu"`
	Memory   *Usage    `json:"memory"`
	Disk     *Usage    `json:"disk"`
	Drives   []Drive   `json:"drives"`
	DiskWait *float64  `json:"diskWait"`
}

func Probe(ctx context.Context, previousCPU *cpu.TimesStat, previousDisk *Usage, refreshDisk bool) (Sample, *cpu.TimesStat) {
	sample := Sample{At: time.Now(), Disk: previousDisk}
	totals, err := cpu.TimesWithContext(ctx, false)
	if err == nil && len(totals) > 0 {
		current := totals[0]
		if previousCPU != nil {
			if value, ok := utilization(*previousCPU, current); ok {
				sample.CPU = &value
			}
		}
		previousCPU = &current
	}
	if stats, err := mem.VirtualMemoryWithContext(ctx); err == nil {
		sample.Memory = &Usage{stats.Used, stats.Total}
	}
	if refreshDisk {
		path, err := os.UserHomeDir()
		if err != nil {
			path = string(filepath.Separator)
		}
		if data, err := disk.UsageWithContext(ctx, path); err == nil {
			sample.Disk = &Usage{data.Used, data.Total}
		} else {
			sample.Disk = nil
		}
	}
	return sample, previousCPU
}

// Guest time is left out: the kernel already counts it in User and Nice.
func total(t cpu.TimesStat) float64 {
	return t.User + t.System + t.Idle + t.Nice + t.Iowait + t.Irq + t.Softirq + t.Steal
}

func utilization(before, after cpu.TimesStat) (float64, bool) {
	elapsed := total(after) - total(before)
	idle := (after.Idle + after.Iowait) - (before.Idle + before.Iowait)
	if elapsed <= 0 || idle < 0 || idle > elapsed {
		return 0, false
	}
	return 100 * (elapsed - idle) / elapsed, true
}
