package ports

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/shirou/gopsutil/v4/process"
)

func Stop(ctx context.Context, pid int32, startedAt int64) error {
	if pid <= 1 || startedAt <= 0 || pid == int32(os.Getpid()) || pid == int32(os.Getppid()) {
		return errors.New("process is protected or its identity is unavailable")
	}
	handle, err := os.FindProcess(int(pid))
	if err != nil {
		return fmt.Errorf("open process: %w", err)
	}
	defer handle.Release()

	current, err := (&process.Process{Pid: pid}).CreateTimeWithContext(ctx)
	if err != nil || current != startedAt {
		return fmt.Errorf("process %d has changed or exited", pid)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := handle.Kill(); err != nil {
		return fmt.Errorf("stop process %d: %w", pid, err)
	}
	return nil
}
