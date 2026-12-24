package projects

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type Agent struct {
	Name      string `json:"name"`
	PID       int32  `json:"pid"`
	StartedAt int64  `json:"startedAt"`
	Memory    uint64 `json:"memory"`
}

type Container struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Memory uint64 `json:"memory"`
}

// Found is one thing that runs in a folder: an agent, a container, a port or, when
// none is set, a job of the queue.
type Found struct {
	Folder    string
	Agent     *Agent
	Container *Container
	Port      uint32
}

type Worktree struct {
	Name       string      `json:"name"`
	Folder     string      `json:"folder"`
	Gone       bool        `json:"gone"` // the folder was deleted
	Agents     []Agent     `json:"agents"`
	Containers []Container `json:"containers"`
	Ports      []uint32    `json:"ports"`
	Memory     uint64      `json:"memory"`
}

// Project is a Git repository with all its worktrees, or a folder outside Git.
type Project struct {
	Name       string     `json:"name"`
	Folder     string     `json:"folder"`
	Agents     int        `json:"agents"`
	Containers int        `json:"containers"`
	Memory     uint64     `json:"memory"`
	Worktrees  []Worktree `json:"worktrees"`
}

// Place tells which project and worktree a folder belongs to.
type Place struct {
	Project  string // the folder that identifies it
	Name     string
	Folder   string // the top of the worktree
	Worktree string
	Git      bool
	Gone     bool
}

func Locate(folder string) Place {
	folder = filepath.Clean(folder)
	if _, err := os.Stat(folder); err != nil {
		// What still runs for a deleted worktree is easy to forget, so it does not
		// join the folder above.
		return Place{Project: folder, Name: filepath.Base(folder), Folder: folder, Worktree: filepath.Base(folder), Gone: true}
	}
	common, top := Repository(folder)
	place := Place{Project: common, Name: projectName(common), Folder: top, Worktree: filepath.Base(top), Git: common != top}
	if common == filepath.Join(top, ".git") {
		place.Worktree = "main"
	}
	return place
}

// projectName leaves out names that only say it is a repository: shop/.git,
// shop/.bare and shop.git are all "shop".
func projectName(common string) string {
	name := filepath.Base(common)
	if parent := filepath.Dir(common); strings.HasPrefix(name, ".") && parent != filepath.Dir(parent) {
		name = filepath.Base(parent)
	}
	return cmp.Or(strings.TrimSuffix(name, ".git"), name)
}

// Group places everything, the project that holds the most memory first. A port
// outside Git shows up only beside something else, because desktop apps listen too.
func Group(found []Found, locate func(string) Place) []Project {
	type key struct{ project, folder string }
	worktrees := map[key]*Worktree{}
	names := map[string]string{}
	add := func(place Place) *Worktree {
		at := key{place.Project, place.Folder}
		if worktrees[at] == nil {
			names[place.Project] = place.Name
			worktrees[at] = &Worktree{
				Name: place.Worktree, Folder: place.Folder, Gone: place.Gone,
				Agents: []Agent{}, Containers: []Container{}, Ports: []uint32{},
			}
		}
		return worktrees[at]
	}
	var later []Found
	for _, one := range found {
		if one.Folder == "" {
			continue
		}
		place := locate(one.Folder)
		if one.Port != 0 && !place.Git {
			later = append(later, one)
			continue
		}
		worktree := add(place)
		switch {
		case one.Agent != nil:
			worktree.Agents = append(worktree.Agents, *one.Agent)
			worktree.Memory += one.Agent.Memory
		case one.Container != nil:
			worktree.Containers = append(worktree.Containers, *one.Container)
			worktree.Memory += one.Container.Memory
		case one.Port != 0:
			worktree.Ports = append(worktree.Ports, one.Port)
		}
	}
	for _, one := range later {
		place := locate(one.Folder)
		if worktree := worktrees[key{place.Project, place.Folder}]; worktree != nil {
			worktree.Ports = append(worktree.Ports, one.Port)
		}
	}
	projects := map[string]*Project{}
	for at, worktree := range worktrees {
		slices.Sort(worktree.Ports)
		worktree.Ports = slices.Compact(worktree.Ports)
		project := projects[at.project]
		if project == nil {
			project = &Project{Name: names[at.project], Folder: at.project}
			projects[at.project] = project
		}
		project.Agents += len(worktree.Agents)
		project.Containers += len(worktree.Containers)
		project.Memory += worktree.Memory
		project.Worktrees = append(project.Worktrees, *worktree)
	}
	result := make([]Project, 0, len(projects))
	for _, project := range projects {
		slices.SortFunc(project.Worktrees, func(a, b Worktree) int {
			return cmp.Or(cmp.Compare(b.Memory, a.Memory), cmp.Compare(a.Folder, b.Folder))
		})
		result = append(result, *project)
	}
	slices.SortFunc(result, func(a, b Project) int {
		return cmp.Or(cmp.Compare(b.Memory, a.Memory), cmp.Compare(a.Folder, b.Folder))
	})
	return result
}
