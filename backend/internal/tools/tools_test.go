package tools

import (
	"context"
	"testing"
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
