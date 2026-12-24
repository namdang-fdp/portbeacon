package docker

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDockerListPreservesPublishedPortsAndProject(t *testing.T) {
	result, err := parseList([]byte(`{"ID":"112233445566","Names":"web","Image":"demo","State":"running","Ports":"127.0.0.1:8080->80/tcp","Labels":"org.demo=x,com.docker.compose.project.working_dir=/src/demo,com.docker.compose.project=sample"}`))
	if err != nil || len(result) != 1 || result[0].Project != "sample" || result[0].Folder != "/src/demo" || result[0].Ports != "127.0.0.1:8080->80/tcp" {
		t.Fatalf("unexpected containers %+v, %v", result, err)
	}
}

func TestRemoteSocketsAndInvalidActionsAreRejected(t *testing.T) {
	for _, host := range []string{"ssh://another-host", "tcp://localhost:2376", "npipe:////remote/pipe/docker_engine"} {
		if localHost(host) {
			t.Fatalf("accepted %s", host)
		}
	}
	if !localHost("npipe:////./pipe/docker_engine") || !localHost("unix:///run/docker.sock") {
		t.Fatal("rejected a local socket")
	}
	for _, args := range [][2]string{{"--all", "stop"}, {"112233445566", "remove"}} {
		if err := Action(context.Background(), args[0], args[1]); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
}

func TestMemoryLeavesOutTheFileCache(t *testing.T) {
	root, id := t.TempDir(), strings.Repeat("ab", 32)
	folder := filepath.Join(root, "system.slice", "docker-"+id+".scope")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"memory.current": "1000\n", "memory.swap.current": "50\n", "memory.stat": "anon 600\ninactive_file 300\nactive_file 10\n",
	} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got := memoryIn(root, id); got != 750 {
		t.Errorf("got %d", got)
	}
	if got := memoryIn(root, strings.Repeat("cd", 32)); got != 0 {
		t.Errorf("a container that is not there holds %d", got)
	}
}

func TestHostPorts(t *testing.T) {
	c := Container{Ports: "0.0.0.0:8000-8002->8000-8002/tcp, [::]:5432->5432/tcp, 6379/tcp"}
	if got := c.HostPorts(); !slices.Equal(got, []uint32{8000, 8001, 8002, 5432}) {
		t.Errorf("%v", got)
	}
}
