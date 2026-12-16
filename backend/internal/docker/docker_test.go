package docker

import (
	"context"
	"testing"
)

func TestDockerListPreservesPublishedPortsAndProject(t *testing.T) {
	result, err := parseList([]byte(`{"ID":"112233445566","Names":"web","Image":"demo","State":"running","Ports":"127.0.0.1:8080->80/tcp","Labels":"org.demo=x,com.docker.compose.project=sample"}`))
	if err != nil || len(result) != 1 || result[0].Project != "sample" || result[0].Ports != "127.0.0.1:8080->80/tcp" {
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
