package projects

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestGroup(t *testing.T) {
	places := map[string]Place{
		"/w/checkout/web": {Project: "/shop/.git", Name: "shop", Folder: "/w/checkout", Worktree: "checkout", Git: true},
		"/w/checkout":     {Project: "/shop/.git", Name: "shop", Folder: "/w/checkout", Worktree: "checkout", Git: true},
		"/shop":           {Project: "/shop/.git", Name: "shop", Folder: "/shop", Worktree: "main", Git: true},
		"/notes":          {Project: "/notes", Name: "notes", Folder: "/notes", Worktree: "notes"},
		"/apps":           {Project: "/apps", Name: "apps", Folder: "/apps", Worktree: "apps"},
	}
	got := Group([]Found{
		{Folder: "/notes", Port: 9000}, // before the agent that makes the folder count
		{Folder: "/notes", Agent: &Agent{Name: "Codex", Memory: 5}},
		{Folder: "/apps", Port: 7000}, // a desktop app
		{Folder: "/w/checkout", Agent: &Agent{Name: "Claude", Memory: 10}},
		{Folder: "/w/checkout/web", Container: &Container{Name: "db", Memory: 20}},
		{Folder: "/w/checkout/web", Port: 5432},
		{Folder: "/w/checkout", Port: 3000},
		{Folder: "/w/checkout", Port: 3000}, // IPv4 and IPv6
		{Folder: "/shop"},                   // only a job
		{Port: 22},
	}, func(folder string) Place { return places[folder] })
	if len(got) != 2 || got[0].Name != "shop" || got[1].Name != "notes" {
		t.Fatalf("%+v", got)
	}
	shop := got[0]
	if shop.Agents != 1 || shop.Containers != 1 || shop.Memory != 30 || len(shop.Worktrees) != 2 {
		t.Errorf("%+v", shop)
	}
	if first := shop.Worktrees[0]; first.Name != "checkout" || !slices.Equal(first.Ports, []uint32{3000, 5432}) || first.Memory != 30 {
		t.Errorf("%+v", first)
	}
	if !slices.Equal(got[1].Worktrees[0].Ports, []uint32{9000}) {
		t.Errorf("%+v", got[1])
	}
}

func TestLocate(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	shop := filepath.Join(root, "shop")
	if err := os.MkdirAll(filepath.Join(shop, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	for folder, want := range map[string]Place{
		shop: {Project: filepath.Join(shop, ".git"), Name: "shop", Folder: shop, Worktree: "main", Git: true},
		// Inside the repository, but deleted: it is not the repository's main folder.
		filepath.Join(shop, "old"): {Project: filepath.Join(shop, "old"), Name: "old", Folder: filepath.Join(shop, "old"), Worktree: "old", Gone: true},
		root:                       {Project: root, Name: filepath.Base(root), Folder: root, Worktree: filepath.Base(root)},
	} {
		if got := Locate(folder); got != want {
			t.Errorf("%s: %+v", folder, got)
		}
	}
	for common, want := range map[string]string{"/x/shop/.git": "shop", "/x/shop/.bare": "shop", "/x/shop.git": "shop", "/x/shop": "shop", "/.dotfiles": ".dotfiles"} {
		if got := projectName(common); got != want {
			t.Errorf("%s: %s", common, got)
		}
	}
}
