package tools

import (
	"context"
	"os"
	"runtime"
	"testing"

	"github.com/shirou/gopsutil/v4/process"
)

func TestToolMatchingUsesProcessNames(t *testing.T) {
	for name, want := range map[string]string{"codex.exe": "Codex", "node": "", "claude": "Claude", "my-ollama-wrapper": ""} {
		if got := aiName(name); got != want {
			t.Errorf("%q: %q, want %q", name, got, want)
		}
	}
}

func TestOllamaNamesIgnoreHeaderAndOptions(t *testing.T) {
	names := ollamaNames("NAME ID SIZE\nqwen2.5:7b 123 4G\n--help 123 4G\n")
	if len(names) != 1 || names[0] != "qwen2.5:7b" {
		t.Fatalf("unexpected models: %v", names)
	}
	if err := Unload(context.Background(), "--help"); err == nil {
		t.Fatal("accepted option as a model name")
	}
}

func TestSessionsGroupWhatAnAgentStarted(t *testing.T) {
	got := sessions([]node{
		{pid: 12, parent: 11, started: 30},                 // started by the tool server
		{pid: 20, parent: 11, started: 40, agent: "Codex"}, // an agent inside another one
		{pid: 21, parent: 20, started: 50},
		{pid: 10, parent: 1, started: 10, agent: "Claude"},
		{pid: 11, parent: 10, started: 20},
		{pid: 13, parent: 10, started: 25},
		{pid: 14, parent: 10, started: 5}, // PID 10 belonged to another process then
		{pid: 1, parent: 0, started: 1},
		{pid: 30, parent: 1, started: 60, agent: "Codex"},
		{pid: 40, parent: 40, started: 70}, // Windows reports a process as its own parent
	})
	want := [][][]int32{{{10}, {11, 12, 20, 21}, {13}}, {{30}}}
	if len(got) != len(want) {
		t.Fatalf("%d sessions, want %d: %v", len(got), len(want), got)
	}
	for i, groups := range want {
		if len(got[i]) != len(groups) {
			t.Fatalf("session %d: %v, want %v", i, got[i], groups)
		}
		for j, pids := range groups {
			if len(got[i][j]) != len(pids) {
				t.Fatalf("session %d group %d: %v, want %v", i, j, got[i][j], pids)
			}
			for k, pid := range pids {
				if got[i][j][k].pid != pid {
					t.Errorf("session %d group %d: %v, want %v", i, j, got[i][j], pids)
				}
			}
		}
	}
}

func TestDescribeNamesTheProgramAndHidesTheRest(t *testing.T) {
	for _, test := range []struct {
		arguments     []string
		name, command string
	}{
		{[]string{"uv", "tool", "uvx", "docs-mcp@latest", "--token", "secret"}, "docs-mcp@latest", "docs-mcp@latest"},
		{[]string{"/usr/bin/node", "--max-old-space-size=512", "/opt/files-mcp/server.js"}, "server.js", "/opt/files-mcp/server.js"},
		{[]string{"npm exec browser-mcp@latest --profile secret"}, "browser-mcp@latest", "browser-mcp@latest"},
		{[]string{"python3.13", "-m", "notes_mcp"}, "notes_mcp", "notes_mcp"},
		{[]string{"uvx", "--from", "git+https://secret@example.com/x", "x-mcp"}, "x-mcp", "x-mcp"},
		{[]string{"uvx", "--from", "x-package", "x-mcp"}, "x-package", "x-package"}, // the known limit
		{[]string{"python3", "-Ic", "secret"}, "process", ""},
		{[]string{"node", "--eval", "secret"}, "process", ""},
		{[]string{"zsh", "-c", "secret"}, "process", ""},
		{[]string{"/opt/tool-server", "secret"}, "process", ""},
		{nil, "process", ""},
	} {
		if name, command := describe("process", test.arguments); name != test.name || command != test.command {
			t.Errorf("%q: %q %q, want %q %q", test.arguments, name, command, test.name, test.command)
		}
	}
}

func TestFootprintOfThisProcess(t *testing.T) {
	memory, swap, estimated := footprint(context.Background(), &process.Process{Pid: int32(os.Getpid())})
	if memory < 1<<20 || swap > memory {
		t.Errorf("memory %d, swap %d", memory, swap)
	}
	if estimated != (runtime.GOOS != "linux") {
		t.Errorf("estimated is %t on %s", estimated, runtime.GOOS)
	}
}
