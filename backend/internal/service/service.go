package service

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"slices"
	"sync"
	"time"

	"github.com/namdang-fdp/portbeacon/backend/internal/devices"
	"github.com/namdang-fdp/portbeacon/backend/internal/docker"
	"github.com/namdang-fdp/portbeacon/backend/internal/gate"
	"github.com/namdang-fdp/portbeacon/backend/internal/host"
	"github.com/namdang-fdp/portbeacon/backend/internal/logs"
	"github.com/namdang-fdp/portbeacon/backend/internal/ports"
	"github.com/namdang-fdp/portbeacon/backend/internal/tools"
	"github.com/shirou/gopsutil/v4/cpu"
)

type Event struct {
	At       time.Time `json:"at"`
	Kind     string    `json:"kind"`
	Endpoint string    `json:"endpoint"`
	Previous []int32   `json:"previous"`
	Current  []int32   `json:"current"`
}

type Snapshot struct {
	At        *time.Time       `json:"at"`
	Listeners []ports.Listener `json:"listeners"`
	Error     string           `json:"error,omitempty"`
}

type Service struct {
	mu       sync.RWMutex
	snapshot Snapshot
	history  []Event
	metrics  []host.Sample
	streams  logs.Registry
	lifetime context.Context
}

func New(ctx context.Context) *Service {
	return &Service{lifetime: ctx, snapshot: Snapshot{Listeners: []ports.Listener{}}, history: []Event{}}
}

func (s *Service) Close() {
	s.streams.Shutdown()
}

func (s *Service) Run(ctx context.Context) {
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for {
		scanCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
		rows, err := ports.Read(scanCtx)
		cancel()
		s.record(rows, err, time.Now())
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (s *Service) SampleHost(ctx context.Context) {
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	var lastDiskRead time.Time
	var disk *host.Usage
	var baseline *cpu.TimesStat
	var drives host.DriveMeter
	for {
		probeCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
		now := time.Now()
		readDisk := now.Sub(lastDiskRead) >= time.Minute
		sample, nextBaseline := host.Probe(probeCtx, baseline, disk, readDisk)
		sample.Drives, sample.DiskWait = drives.Read(probeCtx)
		cancel()
		disk, baseline = sample.Disk, nextBaseline
		if readDisk {
			lastDiskRead = now
		}
		s.mu.Lock()
		s.metrics = append(s.metrics, sample)
		if len(s.metrics) > 120 {
			s.metrics = slices.Clone(s.metrics[len(s.metrics)-120:])
		}
		s.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (s *Service) record(rows []ports.Listener, err error, at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		s.snapshot.Error = err.Error()
		return
	}
	if s.snapshot.At != nil {
		s.history = append(s.history, differences(s.snapshot.Listeners, rows, at)...)
		if len(s.history) > 500 {
			s.history = slices.Clone(s.history[len(s.history)-500:])
		}
	}
	s.snapshot = Snapshot{At: &at, Listeners: rows}
}

type identity struct {
	pid       int32
	name      string
	startedAt int64
}

func endpoints(rows []ports.Listener) map[string][]identity {
	result := make(map[string][]identity)
	for _, row := range rows {
		key := ports.Key(row)
		item := identity{pid: row.PID}
		if row.Owner != nil {
			item.startedAt = row.Owner.StartedAt
			item.name = row.Owner.Name
		}
		result[key] = append(result[key], item)
	}
	for _, values := range result {
		slices.SortFunc(values, func(a, b identity) int { return int(a.pid) - int(b.pid) })
	}
	return result
}

func pids(values []identity) []int32 {
	list := make([]int32, 0, len(values))
	for _, item := range values {
		list = append(list, item.pid)
	}
	return list
}

func names(values []identity) []string {
	list := make([]string, 0, len(values))
	for _, item := range values {
		list = append(list, item.name)
	}
	slices.Sort(list)
	return slices.Compact(list)
}

func differences(before, after []ports.Listener, at time.Time) []Event {
	old, next := endpoints(before), endpoints(after)
	keys := make([]string, 0, len(old)+len(next))
	for endpoint := range old {
		keys = append(keys, endpoint)
	}
	for endpoint := range next {
		if _, ok := old[endpoint]; !ok {
			keys = append(keys, endpoint)
		}
	}
	slices.Sort(keys)
	events := make([]Event, 0)
	for _, endpoint := range keys {
		previous, current := old[endpoint], next[endpoint]
		if slices.Equal(previous, current) {
			continue
		}
		kind := "takeover"
		switch {
		case len(previous) == 0:
			kind = "opened"
		case len(current) == 0:
			kind = "closed"
		case slices.Contains(pids(previous), 0) || slices.Contains(pids(current), 0):
			continue
		case slices.Equal(names(previous), names(current)):
			// The same program back on its own port is a restart, not a conflict.
			events = append(events, Event{at, "closed", endpoint, pids(previous), []int32{}})
			kind, previous = "opened", nil
		}
		events = append(events, Event{at, kind, endpoint, pids(previous), pids(current)})
	}
	return events
}

func (s *Service) Call(ctx context.Context, method string, params json.RawMessage) (any, error) {
	switch method {
	case "health":
		return map[string]any{"protocol": 1, "projects": gate.Supported}, nil
	case "ports":
		s.mu.RLock()
		defer s.mu.RUnlock()
		return s.snapshot, nil
	case "history":
		s.mu.RLock()
		defer s.mu.RUnlock()
		return append([]Event{}, s.history...), nil
	case "clearHistory":
		s.mu.Lock()
		defer s.mu.Unlock()
		s.history = []Event{}
		return nil, nil
	case "sweepTargets":
		s.mu.RLock()
		defer s.mu.RUnlock()
		return ports.Candidates(s.snapshot.Listeners), nil
	case "stopBatch":
		var targets []ports.StopTarget
		if err := json.Unmarshal(params, &targets); err != nil {
			return nil, fmt.Errorf("invalid stop selection")
		}
		return ports.StopBatch(ctx, targets)
	case "processDetail", "stopProcess", "familyTargets":
		var target struct {
			PID       int32 `json:"pid"`
			StartedAt int64 `json:"startedAt"`
		}
		if err := json.Unmarshal(params, &target); err != nil {
			return nil, fmt.Errorf("invalid process identity")
		}
		if method == "familyTargets" {
			return ports.Family(ctx, target.PID, target.StartedAt)
		}
		if method == "stopProcess" {
			return nil, ports.Stop(ctx, target.PID, target.StartedAt)
		}
		return ports.Inspect(ctx, target.PID, target.StartedAt)
	case "logsOpen":
		var target struct {
			Group string `json:"group"`
			ID    string `json:"id"`
		}
		if err := json.Unmarshal(params, &target); err != nil {
			return nil, fmt.Errorf("invalid log source")
		}
		var command func(context.Context) *exec.Cmd
		var err error
		if target.Group == "docker" {
			command, err = docker.LogCommand(ctx, target.ID)
		} else {
			command, err = devices.LogCommand(target.Group, target.ID)
		}
		if err != nil {
			return nil, err
		}
		stream, err := logs.Start(s.lifetime, command)
		if err != nil {
			return nil, err
		}
		return s.streams.Replace(stream), nil
	case "logsRead", "logsClose":
		var target struct {
			ID uint64 `json:"id"`
		}
		if err := json.Unmarshal(params, &target); err != nil {
			return nil, fmt.Errorf("invalid log session")
		}
		if method == "logsRead" {
			return s.streams.Read(target.ID)
		}
		s.streams.Stop(target.ID)
		return nil, nil
	case "exportSnapshot":
		var options struct {
			Directory string `json:"directory"`
			Format    string `json:"format"`
		}
		if err := json.Unmarshal(params, &options); err != nil {
			return nil, fmt.Errorf("invalid export options")
		}
		s.mu.RLock()
		snapshot := s.snapshot
		s.mu.RUnlock()
		if snapshot.At == nil {
			return nil, fmt.Errorf("wait for the first successful scan")
		}
		return ports.Export(options.Directory, options.Format, snapshot.Listeners)
	case "aiTools":
		return tools.AI(ctx)
	case "projects":
		return s.projects(ctx)
	case "gate":
		return gate.Read()
	case "gateJob":
		var target struct {
			Number int    `json:"number"`
			Action string `json:"action"`
		}
		if err := json.Unmarshal(params, &target); err != nil {
			return nil, fmt.Errorf("invalid job")
		}
		return nil, gate.Act(target.Number, target.Action)
	case "gateSet":
		// Only one of the two is there: the switch, or all changed limits.
		var target struct {
			On      *bool         `json:"on"`
			Changes *gate.Changes `json:"changes"`
		}
		if err := json.Unmarshal(params, &target); err != nil {
			return nil, fmt.Errorf("invalid queue settings")
		}
		var err error
		if target.On != nil {
			err = gate.Switch(*target.On)
		} else if target.Changes != nil {
			err = gate.Change(*target.Changes)
		}
		return nil, err
	case "runtimes":
		return tools.Runtimes(ctx)
	case "ollamaUnload":
		var target struct {
			Model string `json:"model"`
		}
		if err := json.Unmarshal(params, &target); err != nil {
			return nil, fmt.Errorf("invalid model")
		}
		return nil, tools.Unload(ctx, target.Model)
	case "androidDevices":
		return devices.Android(ctx)
	case "iosDevices":
		return devices.IOS(ctx)
	case "deviceAction":
		var target struct {
			Group  string `json:"group"`
			ID     string `json:"id"`
			Action string `json:"action"`
			Name   string `json:"name"`
			State  string `json:"state"`
		}
		if err := json.Unmarshal(params, &target); err != nil {
			return nil, fmt.Errorf("invalid device operation")
		}
		return nil, devices.Action(ctx, target.Group, target.ID, target.Name, target.State, target.Action)
	case "dockerList":
		return docker.List(ctx)
	case "dockerAction":
		var target struct {
			ID     string `json:"id"`
			Action string `json:"action"`
		}
		if err := json.Unmarshal(params, &target); err != nil {
			return nil, fmt.Errorf("invalid Docker operation")
		}
		return nil, docker.Action(ctx, target.ID, target.Action)
	case "metrics":
		s.mu.RLock()
		defer s.mu.RUnlock()
		return append([]host.Sample{}, s.metrics...), nil
	default:
		return nil, fmt.Errorf("unknown method %q", method)
	}
}
