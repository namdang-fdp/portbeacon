package tools

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/namdang-fdp/portbeacon/backend/internal/ports"
	"github.com/shirou/gopsutil/v4/process"
)

type Process struct {
	Name      string `json:"name"`
	PID       int32  `json:"pid"`
	StartedAt int64  `json:"startedAt"`
	Memory    uint64 `json:"memory"`
}

type Runtime struct {
	Model  string   `json:"model,omitempty"`
	Name   string   `json:"name"`
	Kind   string   `json:"kind"`
	Status string   `json:"status"`
	Target *Process `json:"target,omitempty"`
}

var modelName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,199}$`)

func commandName(name string) string {
	return strings.TrimSuffix(strings.ToLower(filepath.Base(name)), ".exe")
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

func info(ctx context.Context, p *process.Process, name string) Process {
	resource := Process{Name: name, PID: p.Pid}
	resource.StartedAt, _ = p.CreateTimeWithContext(ctx)
	if usage, err := p.MemoryInfoWithContext(ctx); err == nil {
		resource.Memory = usage.RSS
	}
	return resource
}

func AI(ctx context.Context) ([]Process, error) {
	processes, err := process.ProcessesWithContext(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]Process, 0)
	for _, proc := range processes {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		executable := ports.Name(ctx, proc)
		if name := aiName(executable); name != "" {
			result = append(result, info(ctx, proc, name))
		}
	}
	slices.SortFunc(result, func(a, b Process) int { return strings.Compare(a.Name, b.Name) })
	return result, nil
}

func localOllama(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "ollama", args...)
	for _, env := range cmd.Environ() {
		if !strings.HasPrefix(strings.ToUpper(env), "OLLAMA_HOST=") {
			cmd.Env = append(cmd.Env, env)
		}
	}
	cmd.Env = append(cmd.Env, "OLLAMA_HOST=127.0.0.1:11434")
	return cmd
}

func ollamaOutput(ctx context.Context, action string) string {
	if _, err := exec.LookPath("ollama"); err != nil {
		return ""
	}
	output, _ := localOllama(ctx, action).Output()
	return string(output)
}

func ollamaNames(output string) []string {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	result := make([]string, 0, len(lines))
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) > 1 && fields[0] != "NAME" && modelName.MatchString(fields[0]) {
			result = append(result, fields[0])
		}
	}
	return result
}

func Runtimes(ctx context.Context) ([]Runtime, error) {
	result := make([]Runtime, 0)
	models := ollamaNames(ollamaOutput(ctx, "list"))
	loaded := ollamaNames(ollamaOutput(ctx, "ps"))
	for _, model := range models {
		status := "stored"
		if slices.Contains(loaded, model) {
			status = "loaded"
		}
		result = append(result, Runtime{Model: model, Name: model, Kind: "Ollama", Status: status})
	}
	processes, err := process.ProcessesWithContext(ctx)
	if err != nil {
		return nil, err
	}
	for _, proc := range processes {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		executable, _ := proc.NameWithContext(ctx)
		if commandName(executable) != "java" {
			continue
		}
		arguments, _ := proc.CmdlineSliceWithContext(ctx)
		for _, argument := range arguments {
			name := ""
			switch argument {
			case "org.gradle.launcher.daemon.bootstrap.GradleDaemon":
				name = "Gradle daemon"
			case "org.jetbrains.kotlin.daemon.KotlinCompileDaemon":
				name = "Kotlin compile daemon"
			}
			if name != "" {
				target := info(ctx, proc, name)
				result = append(result, Runtime{Name: name, Kind: "JVM", Status: "running", Target: &target})
				break
			}
		}
	}
	return result, nil
}

func Unload(ctx context.Context, model string) error {
	if !modelName.MatchString(model) {
		return fmt.Errorf("invalid Ollama model name")
	}
	// Run only against the local installation's default endpoint.
	cmd := localOllama(ctx, "stop", model)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("Ollama: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}
