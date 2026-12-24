package tools

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/namdang-fdp/portbeacon/backend/internal/ports"
	"github.com/shirou/gopsutil/v4/process"
)

// Part is a program with everything it started. Memory includes what the system
// moved to swap.
type Part struct {
	Process
	Command string `json:"command,omitempty"`
	Swap    uint64 `json:"swap"`
}

// Session is an AI tool that no other AI tool started. The first part is the
// tool alone, the others are the programs it started.
type Session struct {
	Part
	Directory string `json:"directory,omitempty"`
	Estimated bool   `json:"estimated"`
	Parts     []Part `json:"parts"`
}

type node struct {
	pid, parent int32
	started     int64
	agent       string
}

func aiName(name string) string {
	switch commandName(name) {
	case "claude":
		return "Claude"
	case "codex", "codex-app-server":
		return "Codex"
	case "ollama":
		return "Ollama"
	case "llama-server", "llama-cli":
		return "llama.cpp"
	case "comfyui":
		return "ComfyUI"
	case "vllm":
		return "vLLM"
	case "lmstudio", "lm studio":
		return "LM Studio"
	}
	return ""
}

func tree(children map[int32][]node, root node) []node {
	found, seen := []node{root}, map[int32]bool{root.pid: true}
	for i := 0; i < len(found); i++ {
		for _, child := range children[found[i].pid] {
			if !seen[child.pid] {
				seen[child.pid] = true
				found = append(found, child)
			}
		}
	}
	return found
}

// sessions groups each AI tool with what it started: the tool alone, then one
// group for each program it started directly.
func sessions(nodes []node) [][][]node {
	byPID := make(map[int32]node, len(nodes))
	for _, n := range nodes {
		byPID[n.pid] = n
	}
	children := make(map[int32][]node)
	for _, n := range nodes {
		// A parent younger than its child has only reused the real parent's PID.
		if parent, ok := byPID[n.parent]; ok && n.started >= parent.started {
			children[n.parent] = append(children[n.parent], n)
		}
	}
	nested := make(map[int32]bool)
	for _, n := range nodes {
		if n.agent != "" {
			for _, below := range tree(children, n)[1:] {
				nested[below.pid] = true
			}
		}
	}
	var result [][][]node
	for _, n := range nodes {
		if n.agent == "" || nested[n.pid] {
			continue
		}
		groups := [][]node{{n}}
		for _, child := range children[n.pid] {
			groups = append(groups, tree(children, child))
		}
		result = append(result, groups)
	}
	return result
}

// footprint also counts what was moved to swap. Linux divides shared memory among
// the processes that use it. Elsewhere, and for another user's process, only the
// resident size can be read, so a sum of those is an estimate.
func footprint(ctx context.Context, proc *process.Process) (memory, swap uint64, estimated bool) {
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

var (
	launcher   = regexp.MustCompile(`^(node|deno|bunx?|npm|npx|pnpm|yarn|uvx?|python[\d.]*)$`)
	inlineCode = regexp.MustCompile(`^(-[A-Za-z]*[cep]|--eval|--print)$`)
)

// describe names what a launcher such as node or uv runs. It skips options,
// addresses and inline code, which can hold secrets.
// shortcut: the separate value of an option before the program is taken for the
// program; list each launcher's options if that turns up in real use.
func describe(name string, arguments []string) (string, string) {
	if len(arguments) == 1 {
		// npm replaces its arguments with one line of text.
		arguments = strings.Fields(arguments[0])
	}
	if len(arguments) == 0 || !launcher.MatchString(commandName(arguments[0])) {
		return name, ""
	}
	for _, word := range arguments[1:] {
		if inlineCode.MatchString(word) {
			break
		}
		if strings.HasPrefix(word, "-") || strings.Contains(word, "://") ||
			slices.Contains([]string{"exec", "x", "run", "dlx", "tool", "uvx"}, word) {
			continue
		}
		return filepath.Base(word), word
	}
	return name, ""
}

func AI(ctx context.Context) ([]Session, error) {
	processes, err := process.ProcessesWithContext(ctx)
	if err != nil {
		return nil, err
	}
	byPID := make(map[int32]*process.Process, len(processes))
	nodes := make([]node, 0, len(processes))
	for _, proc := range processes {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		n := node{pid: proc.Pid, agent: aiName(ports.Name(ctx, proc))}
		n.parent, _ = proc.PpidWithContext(ctx)
		n.started, _ = proc.CreateTimeWithContext(ctx)
		byPID[n.pid] = proc
		nodes = append(nodes, n)
	}
	result := make([]Session, 0)
	for _, groups := range sessions(nodes) {
		agent := groups[0][0]
		session := Session{Part: Part{Process: Process{Name: agent.agent, PID: agent.pid, StartedAt: agent.started}}}
		session.Directory, _ = byPID[agent.pid].CwdWithContext(ctx)
		for i, group := range groups {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			top := byPID[group[0].pid]
			part := Part{Process: Process{Name: agent.agent, PID: top.Pid, StartedAt: group[0].started}}
			if i > 0 {
				arguments, _ := top.CmdlineSliceWithContext(ctx)
				part.Name, part.Command = describe(ports.Name(ctx, top), arguments)
			}
			for _, n := range group {
				memory, swap, estimated := footprint(ctx, byPID[n.pid])
				part.Memory += memory
				part.Swap += swap
				session.Estimated = session.Estimated || estimated
			}
			session.Memory += part.Memory
			session.Swap += part.Swap
			session.Parts = append(session.Parts, part)
		}
		slices.SortFunc(session.Parts[1:], heaviest)
		result = append(result, session)
	}
	slices.SortFunc(result, func(a, b Session) int { return heaviest(a.Part, b.Part) })
	return result, nil
}

func heaviest(a, b Part) int {
	return cmp.Or(cmp.Compare(b.Memory, a.Memory), cmp.Compare(a.PID, b.PID))
}
