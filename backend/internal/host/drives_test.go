package host

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/shirou/gopsutil/v4/disk"
)

func TestActivityReportsOnlyWhatTheSystemMeasures(t *testing.T) {
	before := disk.IOCountersStat{Name: "nvme0n1", ReadBytes: 1000, WriteBytes: 500, ReadCount: 10, WriteCount: 10, ReadTime: 40, WriteTime: 60, IoTime: 100}
	after := disk.IOCountersStat{Name: "nvme0n1", ReadBytes: 11000, WriteBytes: 5500, ReadCount: 14, WriteCount: 16, ReadTime: 50, WriteTime: 75, IoTime: 1350}
	drive, ok := activity(before, after, 5*time.Second, "linux")
	if !ok || drive.Read != 2000 || drive.Write != 1000 {
		t.Fatalf("wrong rates: %+v %v", drive, ok)
	}
	if drive.Active == nil || *drive.Active != 25 || drive.Latency == nil || *drive.Latency != 2.5 {
		t.Fatalf("wrong load: active %v, latency %v", drive.Active, drive.Latency)
	}
	if mac, _ := activity(before, after, 5*time.Second, "darwin"); mac.Active != nil || mac.Latency == nil {
		t.Fatal("macOS has a latency but no active time")
	}
	if win, _ := activity(before, after, 5*time.Second, "windows"); win.Active != nil || win.Latency != nil {
		t.Fatal("Windows has neither")
	}
	if idle, ok := activity(after, after, 5*time.Second, "linux"); !ok || idle.Latency != nil || *idle.Active != 0 {
		t.Fatalf("an idle drive has no latency: %+v %v", idle, ok)
	}
	if _, ok := activity(after, before, 5*time.Second, "linux"); ok {
		t.Fatal("accepted counters that went backwards")
	}
}

func TestTemperatureLeavesAnIdleHardDiskAsleep(t *testing.T) {
	block := t.TempDir()
	write := func(path, text string) {
		t.Helper()
		full := filepath.Join(block, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if temperature(block, false) != nil {
		t.Fatal("made up a temperature without a sensor")
	}
	write("device/hwmon/hwmon3/temp1_input", "38850\n")
	write("queue/rotational", "1\n")
	if value := temperature(block, false); value == nil || *value != 38.85 {
		t.Fatalf("want 38.85, got %v", value)
	}
	if temperature(block, true) != nil {
		t.Fatal("read the sensor of an idle hard disk")
	}
	write("queue/rotational", "0\n")
	if temperature(block, true) == nil {
		t.Fatal("skipped an idle solid-state drive")
	}
}

func TestIOStallReadsTheSomeLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "io")
	if _, ok := ioStall(path); ok {
		t.Fatal("reported a stall without the file")
	}
	text := "some avg10=0.85 avg60=1.61 avg300=2.58 total=2500000\nfull avg10=0.77 avg60=1.53 avg300=2.53 total=99\n"
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if value, ok := ioStall(path); !ok || value != 2500*time.Millisecond {
		t.Fatalf("want 2.5s, got %v %v", value, ok)
	}
}
