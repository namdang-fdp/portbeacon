package docker

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Memory reads from Linux what a running container holds, with swap and without
// the file cache, like `docker stats` but at once. It is 0 when Linux does not tell.
func Memory(id string) uint64 { return memoryIn("/sys/fs/cgroup", id) }

func memoryIn(root, id string) uint64 {
	if !containerID.MatchString(id) {
		return 0
	}
	for _, place := range []string{
		"system.slice/docker-" + id + ".scope",
		"docker/" + id,
		"user.slice/user-*.slice/user@*.service/user.slice/docker-" + id + ".scope", // rootless
	} {
		found, _ := filepath.Glob(filepath.Join(root, place))
		if len(found) == 0 {
			continue
		}
		used := number(found[0], "memory.current")
		stat, _ := os.ReadFile(filepath.Join(found[0], "memory.stat"))
		for line := range strings.Lines(string(stat)) {
			if value, ok := strings.CutPrefix(line, "inactive_file "); ok {
				cache, _ := strconv.ParseUint(strings.TrimSpace(value), 10, 64)
				used -= min(cache, used)
			}
		}
		return used + number(found[0], "memory.swap.current")
	}
	return 0
}

func number(folder, file string) uint64 {
	raw, _ := os.ReadFile(filepath.Join(folder, file))
	value, _ := strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64)
	return value
}
