package ports

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/shirou/gopsutil/v4/process"
)

type StopTarget struct {
	PID       int32  `json:"pid"`
	StartedAt int64  `json:"startedAt"`
	Name      string `json:"name"`
	Warning   string `json:"warning,omitempty"`
}

type StopResult struct {
	PID   int32  `json:"pid"`
	Error string `json:"error,omitempty"`
}

var runtimeNames = map[string]string{
	"bun": "JavaScript", "deno": "JavaScript", "node": "JavaScript", "nodejs": "JavaScript",
	"python": "Python", "python3": "Python", "py": "Python",
	"java": "JVM", "javaw": "JVM", "dotnet": ".NET",
	"go": "Go", "ruby": "Ruby", "php": "PHP", "rustc": "Rust",
	"cargo": "Rust", "dart": "Dart",
}

func nameOf(name string) string {
	return strings.TrimSuffix(strings.ToLower(filepath.Base(name)), ".exe")
}

func warning(name string) string {
	switch nameOf(name) {
	case "postgres", "mysqld", "mariadbd", "mongod", "redis-server":
		return "Database process"
	case "code", "cursor", "idea", "devenv", "studio":
		return "Editor or IDE process"
	case "docker", "dockerd", "containerd", "colima":
		return "Container host"
	case "claude", "codex", "ollama", "vllm":
		return "AI tool"
	case "systemd", "launchd", "services", "svchost":
		return "Operating system service"
	}
	return ""
}

func (s Listener) stopTarget() (StopTarget, bool) {
	if s.Owner == nil || s.Owner.PID <= 1 || s.Owner.StartedAt <= 0 {
		return StopTarget{}, false
	}
	owner := s.Owner
	return StopTarget{owner.PID, owner.StartedAt, owner.Name, warning(owner.Name)}, true
}

func Candidates(rows []Listener) map[string][]StopTarget {
	groups := make(map[string][]StopTarget)
	seen := make(map[int32]bool)
	for _, row := range rows {
		target, ok := row.stopTarget()
		if !ok || seen[target.PID] {
			continue
		}
		family := runtimeNames[nameOf(target.Name)]
		if family != "" {
			groups[family] = append(groups[family], target)
			seen[target.PID] = true
		}
	}
	return groups
}

func Family(ctx context.Context, pid int32, startedAt int64) ([]StopTarget, error) {
	root := readOwner(ctx, pid)
	if root == nil || root.StartedAt != startedAt || pid <= 1 || startedAt <= 0 {
		return nil, fmt.Errorf("process %d has changed or exited", pid)
	}
	procs, err := process.ProcessesWithContext(ctx)
	if err != nil {
		return nil, err
	}
	children := make(map[int32][]*process.Process)
	for _, proc := range procs {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if parent, err := proc.PpidWithContext(ctx); err == nil {
			children[parent] = append(children[parent], proc)
		}
	}
	targets := make([]StopTarget, 0)
	visited := map[int32]bool{pid: true}
	// Order descendants before their parent so a selected family cannot orphan
	// a child before its identity is checked.
	var descend func(int32, int64)
	descend = func(parent int32, parentStart int64) {
		for _, child := range children[parent] {
			if visited[child.Pid] {
				continue
			}
			visited[child.Pid] = true
			start, err := child.CreateTimeWithContext(ctx)
			if err != nil || start < parentStart {
				continue
			}
			descend(child.Pid, start)
			name, _ := child.NameWithContext(ctx)
			targets = append(targets, StopTarget{child.Pid, start, name, warning(name)})
		}
	}
	descend(pid, startedAt)
	targets = append(targets, StopTarget{pid, startedAt, root.Name, warning(root.Name)})
	return targets, ctx.Err()
}

func StopBatch(ctx context.Context, targets []StopTarget) ([]StopResult, error) {
	if len(targets) == 0 || len(targets) > 150 {
		return nil, fmt.Errorf("select between 1 and 150 processes")
	}
	seen := make([]int32, 0, len(targets))
	for _, target := range targets {
		if target.PID <= 1 || target.StartedAt <= 0 || slices.Contains(seen, target.PID) {
			return nil, fmt.Errorf("invalid or duplicate target")
		}
		seen = append(seen, target.PID)
	}
	result := make([]StopResult, 0, len(targets))
	for _, target := range targets {
		entry := StopResult{PID: target.PID}
		if err := Stop(ctx, target.PID, target.StartedAt); err != nil {
			entry.Error = err.Error()
		}
		result = append(result, entry)
	}
	return result, nil
}
