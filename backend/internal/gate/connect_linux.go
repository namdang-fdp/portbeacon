package gate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

type setup struct {
	home    string // PortBeacon's folder for the stand-ins, limits and measurements
	user    string
	environ func(string) string
}

func thisUser() (setup, error) {
	user, err := os.UserHomeDir()
	if err != nil {
		return setup{}, err
	}
	data := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		data = filepath.Join(user, ".local", "share")
	}
	return setup{filepath.Join(data, "portbeacon", "gate"), user, os.Getenv}, nil
}

func (s setup) bin() string  { return filepath.Join(s.home, "bin") }
func (s setup) core() string { return filepath.Join(s.home, program) }

func (s setup) on() bool {
	_, err := os.Stat(s.bin())
	return err == nil
}

func quote(text string) string { return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'" }

func (s setup) connections() []Connection {
	var found []Connection
	hook := fmt.Sprintf("[ ! -x %s ] || %s gate hook", quote(s.core()), quote(s.core()))
	claude := s.environ("CLAUDE_CONFIG_DIR")
	if claude == "" {
		claude = filepath.Join(s.user, ".claude")
	}
	if _, err := os.Stat(claude); err == nil {
		found = append(found, Connection{Agent: "Claude", Path: filepath.Join(claude, "settings.json"), Adds: hookEntry(hook)})
	}
	config := s.environ("XDG_CONFIG_HOME")
	if !filepath.IsAbs(config) {
		config = filepath.Join(s.user, ".config")
	}
	// Orca gives each Claude account added there a copy of the settings.
	copies, _ := filepath.Glob(filepath.Join(config, "orca", "claude-profiles", "*", "home", "settings.json"))
	for _, path := range copies {
		found = append(found, Connection{Agent: "Claude in Orca", Path: path, Adds: hookEntry(hook)})
	}
	if _, err := os.Stat(filepath.Join(s.user, ".codex")); err == nil {
		codex := Connection{Agent: "Codex", shell: true, Adds: fmt.Sprintf(
			`if [ -n "$CODEX_THREAD_ID" ] && [ -d %s ]; then export PATH=%s:"$PATH"; fi %s`, quote(s.bin()), quote(s.bin()), shellMark)}
		switch shell := filepath.Base(s.environ("SHELL")); shell {
		case "zsh":
			folder := s.environ("ZDOTDIR")
			if folder == "" {
				folder = s.user
			}
			codex.Path = filepath.Join(folder, ".zshenv")
		case "bash":
			for _, name := range []string{".bash_profile", ".bash_login", ".profile"} {
				codex.Path = filepath.Join(s.user, name)
				if _, err := os.Stat(codex.Path); err == nil {
					break
				}
			}
		default:
			codex.Problem = fmt.Sprintf("the shell %q is not supported, only zsh and bash", shell)
		}
		found = append(found, codex)
	}
	for i := range found {
		raw, err := os.ReadFile(found[i].Path)
		if err != nil {
			continue
		}
		if found[i].shell {
			found[i].Connected = bytes.Contains(raw, []byte(shellMark))
		} else {
			found[i].Connected = bytes.Contains(raw, []byte(marker))
		}
	}
	return found
}

// before is the copy of a file from before PortBeacon changed it.
type before struct {
	Path    string `json:"path"`
	Shell   bool   `json:"shell"`
	Existed bool   `json:"existed"`
	Content []byte `json:"content"`
	After   []byte `json:"after"`
}

func (s setup) copyOf(path string) string {
	return filepath.Join(s.home, "before", hash(path)+".json")
}

func (s setup) connect(c Connection) error {
	if c.Connected || c.Problem != "" {
		return nil
	}
	path, src, mode, err := readLinked(c.Path)
	if err != nil {
		return err
	}
	kept := before{Path: path, Shell: c.shell, Existed: src != nil, Content: src}
	if c.shell {
		kept.After = addLine(src, c.Adds)
	} else if kept.After, err = addHook(src, hookCommand(c.Adds)); err != nil {
		return fmt.Errorf("%s was left alone: %w", c.Path, err)
	}
	raw, err := json.Marshal(kept)
	if err != nil {
		return err
	}
	if err := replaceFile(s.copyOf(path), raw, 0o600); err != nil {
		return err
	}
	return replaceFile(path, kept.After, mode)
}

func readBefore(path string) (before, error) {
	var kept before
	raw, err := os.ReadFile(path)
	if err != nil {
		return kept, err
	}
	return kept, json.Unmarshal(raw, &kept)
}

func hookCommand(entry string) string {
	var group struct {
		Hooks []struct {
			Command string `json:"command"`
		} `json:"hooks"`
	}
	_ = json.Unmarshal([]byte(entry), &group)
	return group.Hooks[0].Command
}

// disconnect puts the file back as it was. If someone changed it meanwhile, only
// PortBeacon's entry goes.
func (s setup) disconnect(c Connection) error {
	if !c.Connected {
		return nil
	}
	path, src, mode, err := readLinked(c.Path)
	if err != nil {
		return err
	}
	if kept, err := readBefore(s.copyOf(path)); err == nil && bytes.Equal(kept.After, src) {
		if !kept.Existed {
			return os.Remove(path)
		}
		return replaceFile(path, kept.Content, mode)
	}
	if c.shell {
		return replaceFile(path, dropLine(src), mode)
	}
	rest, err := dropHook(src)
	if err != nil {
		return fmt.Errorf("%s was left alone: %w", c.Path, err)
	}
	return replaceFile(path, rest, mode)
}

// readLinked follows links, because dotfiles are often kept elsewhere.
func readLinked(path string) (real string, content []byte, mode os.FileMode, err error) {
	real, err = filepath.EvalSymlinks(path)
	if errors.Is(err, fs.ErrNotExist) {
		if _, err := os.Lstat(path); err == nil {
			return "", nil, 0, fmt.Errorf("%s is a link to a file that does not exist", path)
		}
		return path, nil, 0o600, nil
	}
	if err != nil {
		return "", nil, 0, err
	}
	info, err := os.Stat(real)
	if err != nil {
		return "", nil, 0, err
	}
	content, err = os.ReadFile(real)
	if content == nil {
		content = []byte{}
	}
	return real, content, info.Mode().Perm(), err
}

// turnOn installs the stand-ins and connects the agents. A file that cannot be
// changed does not stop the others.
func (s setup) turnOn(path string) error {
	if err := s.install(); err != nil {
		return err
	}
	if err := os.MkdirAll(s.bin(), 0o700); err != nil {
		return err
	}
	s.link(path, true)
	var problems []error
	for _, c := range s.connections() {
		problems = append(problems, s.connect(c))
	}
	return errors.Join(problems...)
}

func (s setup) turnOff() error {
	// The folder goes first: commands that wait see it and start.
	problems := []error{os.RemoveAll(s.bin())}
	connected := s.connections()
	// A shell that sets ZDOTDIR or CLAUDE_CONFIG_DIR has other files than an app
	// started from the desktop.
	copies, _ := filepath.Glob(filepath.Join(s.home, "before", "*.json"))
	for _, path := range copies {
		if kept, err := readBefore(path); err == nil {
			_, err := os.Stat(kept.Path)
			connected = append(connected, Connection{Path: kept.Path, shell: kept.Shell, Connected: err == nil})
		}
	}
	for _, c := range connected {
		// The same file can be in the list twice. By then nothing of ours is in it.
		if raw, err := os.ReadFile(c.Path); err != nil || !bytes.Contains(raw, []byte(marker)) && !bytes.Contains(raw, []byte(shellMark)) {
			continue
		}
		problems = append(problems, s.disconnect(c))
	}
	return errors.Join(append(problems, os.RemoveAll(filepath.Join(s.home, "before")), os.RemoveAll(s.core()))...)
}

// install keeps a copy of this program: an AppImage is gone once the app closes.
func (s setup) install() error {
	self, err := os.ReadFile("/proc/self/exe")
	if err != nil {
		return err
	}
	if installed, err := os.ReadFile(s.core()); err == nil && bytes.Equal(installed, self) {
		return nil
	}
	return replaceFile(s.core(), self, 0o700)
}

// link makes a stand-in for each program found on path, and only for those, so
// that `command -v pnpm` stays true.
func (s setup) link(path string, removeOthers bool) {
	for _, name := range Programs {
		link := filepath.Join(s.bin(), name)
		if realProgram(name, path) != "" {
			_ = os.Symlink(filepath.Join("..", program), link)
		} else if removeOthers {
			_ = os.Remove(link)
		}
	}
}

// shellPath asks the developer's shell, because an app started from the desktop
// does not have the PATH of a terminal.
func shellPath() string {
	own := os.Getenv("PATH")
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	const mark = "portbeacon-path:"
	cmd := exec.CommandContext(ctx, os.Getenv("SHELL"), "-ic", `printf '%s\n' "`+mark+`$PATH"`)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // no terminal it could take over
	cmd.WaitDelay = time.Second
	output, _ := cmd.Output()
	for line := range strings.Lines(string(output)) {
		if _, path, found := strings.Cut(line, mark); found {
			return strings.TrimSpace(path) + ":" + own
		}
	}
	return own
}

// hook runs at the start of a Claude session and adds the stand-ins to its PATH.
// It knows that session's own PATH, so it also adds stand-ins that were missing.
func (s setup) hook() error {
	file := s.environ("CLAUDE_ENV_FILE")
	if file == "" || !s.on() {
		return nil
	}
	s.link(s.environ("PATH"), false)
	out, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "export PATH=%s:\"$PATH\"\n", quote(s.bin()))
	return errors.Join(err, out.Close())
}

// Prepare is called when the window's core starts. It updates the stand-ins after
// an update of the app, and keeps the app's own commands out of the queue.
func Prepare() {
	if s, err := thisUser(); err == nil && s.on() {
		_ = s.install()
	}
	folders := slices.DeleteFunc(filepath.SplitList(os.Getenv("PATH")), func(folder string) bool {
		return slices.ContainsFunc(Programs, func(name string) bool { return standsIn(filepath.Join(folder, name)) })
	})
	_ = os.Setenv("PATH", strings.Join(folders, string(filepath.ListSeparator)))
}

// Supported tells the window whether to show any of this.
const Supported = true

func Read() (State, error) {
	s, err := thisUser()
	if err != nil {
		return State{}, err
	}
	machine, now := readMachine(), readNow()
	state := State{
		On: s.on(), Connections: s.connections(), Machine: machine, Suggested: Suggest(machine),
		Jobs: []Job{}, Available: now.available, DiskWait: now.diskWait,
	}
	state.Changes = readChanges(s.home)
	state.Limits = state.Changes.Apply(state.Suggested)
	if _, err := os.Stat(queueFolder()); err != nil {
		return state, nil
	}
	q, err := openQueue(queueFolder(), s.home)
	if err != nil {
		return state, err
	}
	err = q.locked(func() error {
		at := time.Now()
		for _, job := range q.jobs(at) {
			if job.Started.IsZero() || job.counts(at, state.Limits) {
				state.Jobs = append(state.Jobs, job)
			}
		}
		return nil
	})
	return state, err
}

// Switch turns the queue on or off.
func Switch(on bool) error {
	s, err := thisUser()
	if err != nil {
		return err
	}
	if on {
		return s.turnOn(shellPath())
	}
	return s.turnOff()
}

// Change stores what the developer changed. An empty change follows the suggestion
// again.
func Change(c Changes) error {
	s, err := thisUser()
	if err != nil {
		return err
	}
	machine := readMachine()
	if err := c.Apply(Suggest(machine)).Check(machine); err != nil {
		return err
	}
	return writeChanges(s.home, c)
}

// Act lets a waiting job skip the line, or cancels it.
func Act(number int, action string) error {
	s, err := thisUser()
	if err != nil {
		return err
	}
	q, err := openQueue(queueFolder(), s.home)
	if err != nil {
		return err
	}
	err = q.update(number, func(j *Job) error {
		switch {
		case !j.Started.IsZero():
			return errors.New("this command has already started")
		case action == "run":
			j.RunNow = true
		case action == "cancel":
			j.Cancelled = true
		default:
			return fmt.Errorf("unknown action %q", action)
		}
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return errors.New("this command is not waiting any more")
	}
	return err
}
