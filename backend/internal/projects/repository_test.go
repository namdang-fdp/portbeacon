package projects

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestRepository(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	main, tree := filepath.Join(root, "shop"), filepath.Join(root, "checkout")
	below := filepath.Join(tree, "web", "src")
	for _, args := range [][]string{
		{"init", "-q", main},
		{"-C", main, "-c", "user.name=t", "-c", "user.email=t@localhost", "commit", "-q", "--allow-empty", "-m", "x"},
		{"-C", main, "worktree", "add", "-q", tree},
	} {
		if output, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, output)
		}
	}
	if err := os.MkdirAll(below, 0o700); err != nil {
		t.Fatal(err)
	}
	git := filepath.Join(main, ".git")
	for folder, want := range map[string][2]string{
		main:  {git, main},
		tree:  {git, tree},
		below: {git, tree},
		root:  {root, root},
	} {
		if common, top := Repository(folder); common != want[0] || top != want[1] {
			t.Errorf("%s: %s %s, want %v", folder, common, top, want)
		}
	}
}
