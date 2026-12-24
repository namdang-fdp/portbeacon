package ports

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/shirou/gopsutil/v4/net"
	"github.com/shirou/gopsutil/v4/process"
)

type Listener struct {
	Address string `json:"address"`
	Port    uint32 `json:"port"`
	PID     int32  `json:"pid"`
	Owner   *Owner `json:"owner,omitempty"`
}

type Owner struct {
	PID       int32  `json:"pid"`
	StartedAt int64  `json:"startedAt"`
	Name      string `json:"name"`
	Parent    int32  `json:"parent"`
	Family    int32  `json:"family"`
	Directory string `json:"directory,omitempty"`
	Memory    uint64 `json:"memory"`
}

func Read(ctx context.Context) ([]Listener, error) {
	sockets, err := net.ConnectionsWithContext(ctx, "tcp")
	if err != nil {
		return nil, fmt.Errorf("list TCP sockets: %w", err)
	}
	return assemble(ctx, sockets, readOwner), nil
}

type ownerLookup func(context.Context, int32) *Owner

func assemble(ctx context.Context, sockets []net.ConnectionStat, lookup ownerLookup) []Listener {
	rows := make([]Listener, 0)
	owners := make(map[int32]*Owner)
	seen := make(map[struct {
		address string
		port    uint32
		pid     int32
	}]bool)
	for _, socket := range sockets {
		if socket.Status != "LISTEN" || socket.Laddr.Port == 0 {
			continue
		}
		key := struct {
			address string
			port    uint32
			pid     int32
		}{socket.Laddr.IP, socket.Laddr.Port, socket.Pid}
		if seen[key] {
			continue
		}
		seen[key] = true
		if _, ok := owners[socket.Pid]; !ok && socket.Pid > 0 {
			owners[socket.Pid] = lookup(ctx, socket.Pid)
		}
		rows = append(rows, Listener{key.address, key.port, key.pid, owners[key.pid]})
	}
	for _, owner := range owners {
		if owner == nil {
			continue
		}
		visited := map[int32]bool{owner.PID: true}
		for parent := owners[owner.Parent]; parent != nil && !visited[parent.PID]; parent = owners[parent.Parent] {
			visited[parent.PID] = true
			owner.Family = parent.PID
		}
	}
	slices.SortFunc(rows, func(a, b Listener) int {
		if a.Port != b.Port {
			return int(a.Port) - int(b.Port)
		}
		if a.PID != b.PID {
			return int(a.PID) - int(b.PID)
		}
		return strings.Compare(a.Address, b.Address)
	})
	return rows
}

func readOwner(ctx context.Context, pid int32) *Owner {
	proc, err := process.NewProcessWithContext(ctx, pid)
	if err != nil {
		return nil
	}
	owner := &Owner{PID: pid, Family: pid}
	owner.Name = Name(ctx, proc)
	owner.StartedAt, _ = proc.CreateTimeWithContext(ctx)
	owner.Parent, _ = proc.PpidWithContext(ctx)
	owner.Directory, _ = proc.CwdWithContext(ctx)
	if memory, err := proc.MemoryInfoWithContext(ctx); err == nil && memory != nil {
		owner.Memory = memory.RSS
	}
	return owner
}

// Name is the process name, except that Node calls its main thread "MainThread"
// and Linux reports that for the whole process. The executable says "node".
func Name(ctx context.Context, proc *process.Process) string {
	name, _ := proc.NameWithContext(ctx)
	if strings.HasSuffix(name, "MainThread") {
		if exe, err := proc.ExeWithContext(ctx); err == nil && exe != "" {
			return filepath.Base(exe)
		}
	}
	return name
}

type Detail struct {
	Owner
	Executable string   `json:"executable,omitempty"`
	Arguments  []string `json:"arguments"`
}

func Inspect(ctx context.Context, pid int32, startedAt int64) (Detail, error) {
	if pid < 1 || startedAt <= 0 {
		return Detail{}, fmt.Errorf("process identity is unavailable")
	}
	owner := readOwner(ctx, pid)
	if owner == nil || owner.StartedAt != startedAt {
		return Detail{}, fmt.Errorf("process %d has changed or exited", pid)
	}
	proc := &process.Process{Pid: pid}
	result := Detail{Owner: *owner}
	result.Executable, _ = proc.ExeWithContext(ctx)
	result.Arguments, _ = proc.CmdlineSliceWithContext(ctx)
	stillRunning := readOwner(ctx, pid)
	if stillRunning == nil || stillRunning.StartedAt != startedAt {
		return Detail{}, fmt.Errorf("process %d changed while reading details", pid)
	}
	return result, nil
}

func Key(row Listener) string {
	return row.Address + ":" + strconv.FormatUint(uint64(row.Port), 10)
}
