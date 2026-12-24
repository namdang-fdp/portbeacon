package gate

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testSetup(t *testing.T, shell string) setup {
	user := t.TempDir()
	environ := map[string]string{"SHELL": shell}
	for _, folder := range []string{".claude", ".codex", ".config/orca/claude-profiles/one/home"} {
		if err := os.MkdirAll(filepath.Join(user, folder), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return setup{filepath.Join(user, "data", "gate"), user, func(name string) string { return environ[name] }}
}

func write(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestOnAndOffLeaveTheFilesAsTheyWere(t *testing.T) {
	s := testSetup(t, "/usr/bin/zsh")
	dotfiles := t.TempDir()
	settings, orca := filepath.Join(s.user, ".claude/settings.json"), filepath.Join(s.user, ".config/orca/claude-profiles/one/home/settings.json")
	const claude = "{\n  \"env\": {\"A\": \"1\"},\n  \"hooks\": {\n    \"SessionStart\": [\n      { \"hooks\": [] }\n    ]\n  }\n}"
	write(t, settings, claude, 0o600)
	write(t, orca, "{}", 0o600)
	// The shell's file is a link into a dotfiles folder, and its last line is open.
	write(t, filepath.Join(dotfiles, "zshenv"), "export A=1", 0o644)
	if err := os.Symlink(filepath.Join(dotfiles, "zshenv"), filepath.Join(s.user, ".zshenv")); err != nil {
		t.Fatal(err)
	}
	for range 2 { // also a second time
		for range 2 { // on twice adds it once
			if err := s.turnOn(os.Getenv("PATH")); err != nil {
				t.Fatal(err)
			}
		}
		for _, c := range s.connections() {
			if !c.Connected || strings.Count(read(t, c.Path), "gate hook") > 1 || strings.Count(read(t, c.Path), shellMark) > 1 {
				t.Errorf("%+v\n%s", c, read(t, c.Path))
			}
		}
		if _, err := os.Stat(filepath.Join(s.bin(), "go")); err != nil {
			t.Error("no stand-in for a program that exists:", err)
		}
		if err := s.turnOff(); err != nil {
			t.Fatal(err)
		}
		if read(t, settings) != claude || read(t, orca) != "{}" || read(t, filepath.Join(dotfiles, "zshenv")) != "export A=1" {
			t.Errorf("not as before:\n%s\n%s\n%s", read(t, settings), read(t, orca), read(t, filepath.Join(dotfiles, "zshenv")))
		}
	}
	if info, err := os.Lstat(filepath.Join(s.user, ".zshenv")); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Error("the link was replaced")
	}
	if info, _ := os.Stat(filepath.Join(dotfiles, "zshenv")); info.Mode().Perm() != 0o644 {
		t.Errorf("mode is now %v", info.Mode())
	}
}

func TestOffKeepsWhatOthersChangedMeanwhile(t *testing.T) {
	s := testSetup(t, "/bin/bash")
	settings, profile := filepath.Join(s.user, ".claude/settings.json"), filepath.Join(s.user, ".profile")
	write(t, settings, `{"model": "x"}`, 0o600)
	if err := s.turnOn(os.Getenv("PATH")); err != nil {
		t.Fatal(err)
	}
	write(t, settings, strings.Replace(read(t, settings), `"x"`, `"y"`, 1), 0o600)
	write(t, profile, "export A=1\n"+read(t, profile)+"export B=2\n", 0o600)
	if err := s.turnOff(); err != nil {
		t.Fatal(err)
	}
	if got := read(t, settings); !strings.Contains(got, `"model": "y"`) || strings.Contains(got, "portbeacon") {
		t.Error(got)
	}
	if got := read(t, profile); got != "export A=1\nexport B=2\n" {
		t.Errorf("%q", got)
	}
}

func TestOneFileThatCannotBeChangedDoesNotStopTheRest(t *testing.T) {
	s := testSetup(t, "/usr/bin/zsh")
	settings := filepath.Join(s.user, ".claude/settings.json")
	write(t, settings, "{ // mine\n}", 0o600)
	err := s.turnOn(os.Getenv("PATH"))
	if err == nil || !strings.Contains(err.Error(), settings) || read(t, settings) != "{ // mine\n}" {
		t.Errorf("%v\n%s", err, read(t, settings))
	}
	if !strings.Contains(read(t, filepath.Join(s.user, ".zshenv")), shellMark) {
		t.Error("Codex was not connected")
	}
	if err := s.turnOff(); err != nil {
		t.Error(err)
	}
	// It did not exist before.
	if _, err := os.Stat(filepath.Join(s.user, ".zshenv")); err == nil {
		t.Error("a file that was made is still there")
	}
}

func TestUnknownShellIsSaidAndNothingIsWritten(t *testing.T) {
	s := testSetup(t, "/usr/bin/fish")
	if err := s.turnOn(os.Getenv("PATH")); err != nil {
		t.Fatal(err)
	}
	for _, c := range s.connections() {
		if c.Agent == "Codex" && (c.Problem == "" || c.Connected || c.Path != "") {
			t.Errorf("%+v", c)
		}
	}
}

func TestYesIsNeeded(t *testing.T) {
	s := testSetup(t, "/usr/bin/zsh")
	var out bytes.Buffer
	if err := turnOnAfterYes(s, false, strings.NewReader("\n"), &out); err == nil || s.on() {
		t.Error("turned on without a yes")
	}
	for _, c := range s.connections() {
		if !strings.Contains(out.String(), c.Path) || !strings.Contains(out.String(), c.Adds) {
			t.Errorf("does not show %s\n%s", c.Path, out.String())
		}
	}
}

func TestDeviceOfAFolder(t *testing.T) {
	const mounts = `28 1 0:25 /@ / rw shared:1 - btrfs /dev/nvme0n1p2 rw,subvol=/@
40 28 0:25 /@home /home rw - btrfs /dev/sdb1 rw
41 28 8:1 / /homes rw - ext4 /dev/sdc1 rw
`
	for folder, want := range map[string]string{"/home/x": "/dev/sdb1", "/homes/x": "/dev/sdc1", "/srv": "/dev/nvme0n1p2", "/home": "/dev/sdb1"} {
		if got := deviceOf(mounts, folder); got != want {
			t.Errorf("%s: %s, want %s", folder, got, want)
		}
	}
}

func TestSetReadsLimits(t *testing.T) {
	c, err := Changes{}.with("keep-free", "2.5")
	if err != nil || *c.KeepFree != 5*gib/2 {
		t.Errorf("%+v %v", c, err)
	}
	if c, err = c.with("keep-free", "suggested"); err != nil || c.KeepFree != nil {
		t.Errorf("%+v %v", c, err)
	}
	for _, bad := range [][2]string{{"jobs", "1.5"}, {"jobs", "x"}, {"jobs", "-1"}, {"disk", "NaN"}, {"other", "1"}, {"hold", "1e99"}} {
		if _, err := (Changes{}).with(bad[0], bad[1]); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}

func TestOffAlsoFindsWhatAnotherShellConnected(t *testing.T) {
	s := testSetup(t, "/usr/bin/zsh")
	folder := t.TempDir()
	write(t, filepath.Join(folder, ".zshenv"), "export A=1\n", 0o600)
	terminal := s
	terminal.environ = func(name string) string {
		if name == "ZDOTDIR" {
			return folder
		}
		return s.environ(name)
	}
	if err := terminal.turnOn(os.Getenv("PATH")); err != nil {
		t.Fatal(err)
	}
	if err := s.turnOff(); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(folder, ".zshenv")); got != "export A=1\n" {
		t.Errorf("%q", got)
	}
}
