package docker

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

type Container struct {
	ID      string `json:"ID"`
	Names   string `json:"Names"`
	Image   string `json:"Image"`
	State   string `json:"State"`
	Status  string `json:"Status"`
	Ports   string `json:"Ports"`
	Project string `json:"Project"`
	// Folder is where Docker Compose was started.
	Folder string `json:"Folder"`
}

var containerID = regexp.MustCompile(`^[a-f0-9]{12,64}$`)

func run(ctx context.Context, args ...string) ([]byte, error) {
	return output(exec.CommandContext(ctx, "docker", args...))
}

// output keeps stderr out of the result: the CLI prints warnings there, and the
// result is parsed.
func output(cmd *exec.Cmd) ([]byte, error) {
	result, err := cmd.Output()
	if err == nil {
		return result, nil
	}
	if failure, ok := err.(*exec.ExitError); ok {
		message := strings.TrimSpace(string(failure.Stderr))
		if message != "" {
			return nil, fmt.Errorf("Docker: %s", message)
		}
	}
	return nil, fmt.Errorf("Docker: %w", err)
}

func localHost(host string) bool {
	return strings.HasPrefix(host, "unix:///") || strings.HasPrefix(host, "npipe:////./pipe/")
}

func local(ctx context.Context) ([]string, error) {
	// DOCKER_CONTEXT takes precedence over DOCKER_HOST in the Docker CLI.
	if os.Getenv("DOCKER_CONTEXT") == "" {
		if host := os.Getenv("DOCKER_HOST"); host != "" {
			if !localHost(host) {
				return nil, fmt.Errorf("Docker host is not a local socket")
			}
			return []string{"--host", host}, nil
		}
	}
	current, err := run(ctx, "context", "show")
	if err != nil {
		return nil, err
	}
	contextName := strings.TrimSpace(string(current))
	if contextName == "" || strings.HasPrefix(contextName, "-") {
		return nil, fmt.Errorf("Docker context name is unavailable")
	}
	host, err := run(ctx, "context", "inspect", "--format", "{{.Endpoints.docker.Host}}", contextName)
	if err != nil {
		return nil, err
	}
	endpoint := strings.TrimSpace(string(host))
	if !localHost(endpoint) {
		return nil, fmt.Errorf("Docker context is not a local socket")
	}
	// Pin the inspected endpoint so a context change cannot redirect an action.
	return []string{"--host", endpoint}, nil
}

func parseList(raw []byte) ([]Container, error) {
	list := make([]Container, 0)
	scan := bufio.NewScanner(bytes.NewReader(raw))
	scan.Buffer(make([]byte, 4096), 256*1024)
	for scan.Scan() {
		var item struct {
			Container
			Labels string
		}
		if err := json.Unmarshal(scan.Bytes(), &item); err != nil {
			return nil, fmt.Errorf("decode Docker container: %w", err)
		}
		if !containerID.MatchString(item.ID) {
			return nil, fmt.Errorf("invalid Docker container ID")
		}
		for _, label := range strings.Split(item.Labels, ",") {
			if value, ok := strings.CutPrefix(label, "com.docker.compose.project="); ok {
				item.Project = value
			}
			if value, ok := strings.CutPrefix(label, "com.docker.compose.project.working_dir="); ok {
				item.Folder = value
			}
		}
		list = append(list, item.Container)
	}
	return list, scan.Err()
}

var published = regexp.MustCompile(`:(\d+)(?:-(\d+))?->`)

// HostPorts are the ports of this machine that lead to the container. Docker's own
// process holds them, so nothing else tells where they belong.
func (c Container) HostPorts() []uint32 {
	var found []uint32
	for _, match := range published.FindAllStringSubmatch(c.Ports, -1) {
		first, _ := strconv.ParseUint(match[1], 10, 16)
		last, _ := strconv.ParseUint(match[2], 10, 16)
		for port := first; port <= max(first, min(last, first+50)); port++ {
			found = append(found, uint32(port))
		}
	}
	return found
}

func List(ctx context.Context) ([]Container, error) {
	args, err := local(ctx)
	if err != nil {
		return nil, err
	}
	output, err := runLocal(ctx, append(args, "ps", "-a", "--no-trunc", "--format", "{{json .}}")...)
	if err != nil {
		return nil, err
	}
	return parseList(output)
}

func Action(ctx context.Context, id, action string) error {
	if !containerID.MatchString(id) {
		return fmt.Errorf("invalid Docker container ID")
	}
	switch action {
	case "start", "stop", "restart":
	default:
		return fmt.Errorf("unsupported Docker operation")
	}
	args, err := local(ctx)
	if err != nil {
		return err
	}
	args = append(args, action)
	_, err = runLocal(ctx, append(args, id)...)
	return err
}

func localCommand(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "docker", args...)
	for _, env := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(env), "DOCKER_CONTEXT=") {
			cmd.Env = append(cmd.Env, env)
		}
	}
	return cmd
}

func runLocal(ctx context.Context, args ...string) ([]byte, error) {
	return output(localCommand(ctx, args...))
}

func LogCommand(ctx context.Context, id string) (func(context.Context) *exec.Cmd, error) {
	if !containerID.MatchString(id) {
		return nil, fmt.Errorf("invalid Docker container ID")
	}
	args, err := local(ctx)
	if err != nil {
		return nil, err
	}
	args = append(args, "logs", "--follow", "--timestamps", "--tail", "80", id)
	return func(ctx context.Context) *exec.Cmd { return localCommand(ctx, args...) }, nil
}
