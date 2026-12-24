package service

import (
	"context"
	"errors"
	"os/exec"

	"github.com/namdang-fdp/portbeacon/backend/internal/docker"
	"github.com/namdang-fdp/portbeacon/backend/internal/gate"
	"github.com/namdang-fdp/portbeacon/backend/internal/projects"
	"github.com/namdang-fdp/portbeacon/backend/internal/tools"
)

type placedJob struct {
	gate.Job
	Project  string `json:"project"`
	Worktree string `json:"worktree"`
}

type projectsView struct {
	On        bool               `json:"on"`
	Jobs      []placedJob        `json:"jobs"`
	Available uint64             `json:"available"`
	DiskWait  float64            `json:"diskWait"`
	Projects  []projects.Project `json:"projects"`
	Unplaced  int                `json:"unplaced"` // running containers that Compose did not start
	Problem   string             `json:"problem"`
}

// projects puts together what runs in each project. A source that fails takes only
// its own part away.
func (s *Service) projects(ctx context.Context) (projectsView, error) {
	if !gate.Supported {
		return projectsView{}, errors.New("projects are shown on Linux only")
	}
	var found []projects.Found
	var problems []error

	state, err := gate.Read()
	problems = append(problems, err)
	view := projectsView{On: state.On, Jobs: []placedJob{}, Available: state.Available, DiskWait: state.DiskWait}
	for _, job := range state.Jobs {
		place := projects.Locate(job.Folder)
		view.Jobs = append(view.Jobs, placedJob{job, place.Name, place.Worktree})
		found = append(found, projects.Found{Folder: job.Folder})
	}

	agents, err := tools.AI(ctx)
	problems = append(problems, err)
	for _, agent := range agents {
		if agent.Name == "Claude" || agent.Name == "Codex" {
			found = append(found, projects.Found{Folder: agent.Directory, Agent: &projects.Agent{
				Name: agent.Name, PID: agent.PID, StartedAt: agent.StartedAt, Memory: agent.Memory,
			}})
		}
	}

	containers, err := docker.List(ctx)
	if !errors.Is(err, exec.ErrNotFound) { // a machine without Docker is no fault
		problems = append(problems, err)
	}
	for _, container := range containers {
		if container.State != "running" {
			continue
		}
		if container.Folder == "" {
			view.Unplaced++
			continue
		}
		found = append(found, projects.Found{Folder: container.Folder, Container: &projects.Container{
			ID: container.ID, Name: container.Names, Memory: docker.Memory(container.ID),
		}})
		for _, port := range container.HostPorts() {
			found = append(found, projects.Found{Folder: container.Folder, Port: port})
		}
	}

	s.mu.RLock()
	for _, listener := range s.snapshot.Listeners {
		if listener.Owner != nil {
			found = append(found, projects.Found{Folder: listener.Owner.Directory, Port: listener.Port})
		}
	}
	s.mu.RUnlock()

	view.Projects = projects.Group(found, projects.Locate)
	if err := errors.Join(problems...); err != nil {
		view.Problem = err.Error()
	}
	return view, nil
}
