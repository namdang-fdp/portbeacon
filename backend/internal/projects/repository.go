// Package projects groups what runs on the machine by Git repository.
package projects

import (
	"os"
	"path/filepath"
	"strings"
)

// Repository returns the folder all worktrees of a repository share and the top
// of the worktree the given folder is in. Outside Git both are the folder itself.
// It reads files only, because it runs before every heavy command.
func Repository(folder string) (common, top string) {
	folder = filepath.Clean(folder)
	for top = folder; ; top = filepath.Dir(top) {
		git := filepath.Join(top, ".git")
		if info, err := os.Stat(git); err == nil {
			if info.IsDir() {
				return git, top
			}
			if common := linked(git); common != "" {
				return common, top
			}
		}
		if top == filepath.Dir(top) {
			return folder, folder
		}
	}
}

// linked follows the .git file of a worktree or a submodule.
func linked(file string) string {
	raw, err := os.ReadFile(file)
	directory, found := strings.CutPrefix(strings.TrimSpace(string(raw)), "gitdir:")
	if err != nil || !found {
		return ""
	}
	directory = strings.TrimSpace(directory)
	if !filepath.IsAbs(directory) {
		directory = filepath.Join(filepath.Dir(file), directory)
	}
	raw, err = os.ReadFile(filepath.Join(directory, "commondir"))
	if err != nil {
		return directory
	}
	common := strings.TrimSpace(string(raw))
	if !filepath.IsAbs(common) {
		common = filepath.Join(directory, common)
	}
	return filepath.Clean(common)
}
