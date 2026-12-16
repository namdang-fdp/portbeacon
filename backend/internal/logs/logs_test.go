package logs

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestRegistryReleasesChildrenAndRejectsStaleTokens(t *testing.T) {
	if os.Getenv("PORTBEACON_LOG_FIXTURE") == "1" {
		fmt.Println(strings.Repeat("a", 20_000))
		fmt.Println("fixture ready")
		time.Sleep(15 * time.Second)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	stream, err := Start(ctx, func(childCtx context.Context) *exec.Cmd {
		cmd := exec.CommandContext(childCtx, os.Args[0], "-test.run=^TestRegistryReleasesChildrenAndRejectsStaleTokens$")
		cmd.Env = append(os.Environ(), "PORTBEACON_LOG_FIXTURE=1")
		return cmd
	})
	if err != nil {
		t.Fatal(err)
	}
	registry := &Registry{}
	id := registry.Replace(stream)
	defer registry.Shutdown()
	for {
		snapshot, err := registry.Read(id)
		if err != nil {
			t.Fatal(err)
		}
		if len(snapshot.Lines) >= 2 {
			if !strings.HasSuffix(snapshot.Lines[0], "…") || snapshot.Lines[1] != "fixture ready" {
				t.Fatalf("invalid fixture lines: %d lines", len(snapshot.Lines))
			}
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("fixture produced no logs")
		case <-time.After(20 * time.Millisecond):
		}
	}
	registry.Stop(id)
	if _, err := registry.Read(id); err == nil {
		t.Fatal("stale stream still readable")
	}
	select {
	case <-stream.done:
	case <-ctx.Done():
		t.Fatal("fixture did not exit after cancellation")
	}
}
