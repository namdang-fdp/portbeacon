package ports

import (
	"context"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/shirou/gopsutil/v4/process"
)

func TestStopFixture(t *testing.T) {
	if os.Getenv("PORTBEACON_STOP_FIXTURE") == "1" {
		time.Sleep(15 * time.Second)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestStopFixture$")
	child.Env = append(os.Environ(), "PORTBEACON_STOP_FIXTURE=1")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = child.Process.Kill()
		_ = child.Wait()
	}()
	pid := int32(child.Process.Pid)
	start, err := (&process.Process{Pid: pid}).CreateTimeWithContext(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := Stop(ctx, pid, start+1000); err == nil {
		t.Fatal("stale process identity was accepted")
	}
	if err := Stop(ctx, int32(os.Getpid()), start); err == nil {
		t.Fatal("service PID was not protected")
	}
	if err := Stop(ctx, pid, start); err != nil {
		t.Fatal(err)
	}
	if err := child.Wait(); err == nil {
		t.Fatal("fixture was expected to exit unsuccessfully")
	}
}
