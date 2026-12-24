package gate

import (
	"path/filepath"
	"slices"
	"strings"
)

// Programs are the names a stand-in answers to.
var Programs = []string{"docker", "npm", "npx", "pnpm", "yarn", "bun", "bunx", "cargo", "go", "mvn", "gradle", "java", "pytest"}

var (
	scripts = []string{"test", "t", "run", "run-script", "install", "i", "ci", "add", "exec", "x", "dlx", "start", "dev", "build"}
	heavy   = map[string][]string{
		"docker": {"build", "buildx", "run", "compose"},
		"npm":    scripts, "pnpm": scripts, "yarn": scripts, "bun": scripts,
		"go":    {"build", "test", "run", "vet", "install"},
		"cargo": {"build", "b", "test", "t", "run", "r", "check", "c", "clippy", "install"},
	}
	compose = []string{"up", "build", "run"}
	goals   = []string{"clean", "compile", "test", "package", "verify", "install", "deploy", "assemble", "build", "check", "run", "bootRun"}
	// Options followed by a value of their own, which is not the subcommand.
	valued = map[string][]string{
		"docker": {"--context", "-c", "--host", "-H", "--config", "--log-level", "-l", "--file", "-f", "--project-name", "-p", "--project-directory", "--profile", "--env-file", "--parallel", "--progress", "--ansi"},
		"npm":    {"--prefix", "-C", "--workspace", "-w"},
		"pnpm":   {"--dir", "-C", "--filter", "-F"},
		"yarn":   {"--cwd"},
		"bun":    {"--cwd", "--filter", "-F"},
		"go":     {"-C"},
		"cargo":  {"-C", "--manifest-path", "--config", "--color", "-Z"},
	}
)

// words returns the arguments that are not options, nor the value of one.
func words(program string, args []string) []string {
	var found []string
	for i := 0; i < len(args); i++ {
		switch {
		case slices.Contains(valued[program], args[i]):
			i++
		case program == "cargo" && strings.HasPrefix(args[i], "+"):
		case !strings.HasPrefix(args[i], "-"):
			found = append(found, args[i])
		}
	}
	return found
}

// kind names a command without anything that could be a secret, and tells whether
// it can be heavy.
func kind(program string, args []string) (string, bool) {
	if len(args) > 0 && slices.Contains([]string{"--version", "-version", "--help", "-h", "-help"}, args[0]) ||
		// With more words, or for pytest, -v asks for more output.
		len(args) == 1 && (args[0] == "-V" || args[0] == "-v" && program != "pytest") {
		return program, false
	}
	found := words(program, args)
	switch program {
	case "java":
		for _, arg := range args {
			switch {
			case strings.HasSuffix(arg, "GradleWrapperMain"):
				return "gradlew", true
			case strings.HasSuffix(arg, "MavenWrapperMain"):
				return "mvnw", true
			}
		}
		return program, true
	case "mvn", "gradle":
		for _, word := range found {
			if slices.Contains(goals, word) {
				return program + " " + word, true
			}
		}
		return program, true
	case "npx", "bunx":
		if len(found) > 0 && !strings.Contains(found[0], "://") {
			return program + " " + filepath.Base(found[0]), true
		}
		return program, true
	case "pytest":
		return program, true
	case "yarn":
		if len(found) == 0 {
			return "yarn install", true
		}
		if found[0] == "workspace" && len(found) > 2 {
			found = found[2:]
		}
	}
	if len(found) == 0 || !slices.Contains(heavy[program], found[0]) {
		return program, false
	}
	name := program + " " + found[0]
	switch {
	case name == "docker compose":
		if len(found) < 2 || !slices.Contains(compose, found[1]) {
			return name, false
		}
		return name + " " + found[1], true
	case (found[0] == "run" || found[0] == "run-script") && program != "docker" && program != "go" && program != "cargo":
		if len(found) > 1 {
			name += " " + filepath.Base(found[1])
		}
	}
	return name, true
}
