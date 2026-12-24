package gate

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// bench runs the finished program against fake ones, because what matters here is
// between processes.
type bench struct {
	t           *testing.T
	home, fakes string
	queue       *queue
	environ     []string
}

var finished string // the folder with the finished program

func TestMain(m *testing.M) {
	var err error
	if finished, err = os.MkdirTemp("", "gate"); err == nil {
		var output []byte
		if output, err = exec.Command("go", "build", "-o", finished, "../../cmd/portbeacon").CombinedOutput(); err != nil {
			err = fmt.Errorf("%w\n%s", err, output)
		}
	}
	code := 1
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	} else {
		code = m.Run()
	}
	_ = os.RemoveAll(finished)
	os.Exit(code)
}

func newBench(t *testing.T, l Limits) *bench {
	t.Helper()
	t.Parallel()
	root := t.TempDir()
	b := &bench{t: t, home: filepath.Join(root, "gate"), fakes: filepath.Join(root, "fakes")}
	for _, folder := range []string{filepath.Join(b.home, "bin"), b.fakes} {
		if err := os.MkdirAll(folder, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	// A link, because a file that is being written cannot be run, and the parallel
	// tests start processes that inherit it.
	if err := os.Link(filepath.Join(finished, "portbeacon"), filepath.Join(b.home, program)); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(b.fakes, "npm"), "#!/bin/sh\neval \"$DOES\"\n", 0o755)
	for _, name := range []string{"npm", "go", "docker"} {
		if err := os.Symlink("../"+program, filepath.Join(b.home, "bin", name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writeChanges(b.home, Changes{&l.KeepFree, &l.Jobs, &l.Disk, &l.Hold}); err != nil {
		t.Fatal(err)
	}
	b.environ = append(os.Environ(), held+"=", "CLAUDECODE=1", "CODEX_THREAD_ID=", "PORTBEACON_QUEUE="+filepath.Join(root, "queue"),
		"PATH="+filepath.Join(b.home, "bin")+":"+b.fakes+":/usr/bin:/bin")
	q, err := openQueue(filepath.Join(root, "queue"), b.home)
	if err != nil {
		t.Fatal(err)
	}
	b.queue = q
	t.Cleanup(b.measured)
	return b
}

// measured waits for the watchers, which still write after their command has ended.
func (b *bench) measured() {
	b.t.Helper()
	b.until("the watchers have ended", func() bool {
		return exec.Command("pgrep", "-f", "gate watching .*"+filepath.Dir(b.home)).Run() != nil
	})
}

func (b *bench) npm(does string, args ...string) *exec.Cmd {
	cmd := exec.Command(filepath.Join(b.home, "bin", "npm"), append([]string{"test"}, args...)...)
	cmd.Env = append(b.environ[:len(b.environ):len(b.environ)], "DOES="+does)
	cmd.Dir = b.fakes
	return cmd
}

func (b *bench) jobs() (found []Job) {
	b.t.Helper()
	if err := b.queue.locked(func() error { found = b.queue.jobs(time.Now()); return nil }); err != nil {
		b.t.Fatal(err)
	}
	return found
}

func (b *bench) until(what string, true_ func() bool) {
	b.t.Helper()
	for range 150 {
		if true_() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	b.t.Fatalf("still not: %s\n%+v", what, b.jobs())
}

var oneAtATime = Limits{KeepFree: 1, Jobs: 1, Disk: 100, Hold: 10}

func TestTheCommandIsTheRealOne(t *testing.T) {
	b := newBench(t, oneAtATime)
	cmd := b.npm(`cat; cat <&3; printf '%s|' "$@"; echo err >&2; exit 7`, "two words", "a\nb", "")
	cmd.Stdin = strings.NewReader("input ")
	extra := filepath.Join(t.TempDir(), "extra")
	write(t, extra, "third ", 0o600)
	file, err := os.Open(extra)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	cmd.ExtraFiles = []*os.File{file}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	if want := "input third test|two words|a\nb||"; stdout.String() != want || stderr.String() != "err\n" || cmd.ProcessState.ExitCode() != 7 {
		t.Errorf("%q %q %v", stdout.String(), stderr.String(), err)
	}
	b.until("the place is given back", func() bool { return len(b.jobs()) == 0 })
	b.measured()
	h := readHistory(b.home, recordOf(b))
	if len(h.All) != 1 || h.All[0].Seconds <= 0 || h.Name != "npm test" {
		t.Errorf("it learned %+v", h)
	}
	raw, _ := os.ReadFile(filepath.Join(b.queue.dir, "log.jsonl"))
	if !strings.Contains(string(raw), `"starts"`) || strings.Contains(string(raw), "two words") {
		t.Errorf("log: %s", raw)
	}
}

func recordOf(b *bench) string {
	paths, _ := filepath.Glob(filepath.Join(b.home, "runs", "*.json"))
	if len(paths) == 0 {
		return ""
	}
	return strings.TrimSuffix(filepath.Base(paths[0]), ".json")
}

// Whoever waits looks at the queue all the time, also right after a command ended
// and before its watcher has noticed.
func TestSomeoneWaitsWhenACommandEnds(t *testing.T) {
	b := newBench(t, oneAtATime)
	if err := b.npm("sleep 1.2").Run(); err != nil {
		t.Fatal(err)
	}
	if jobs := b.jobs(); len(jobs) != 0 {
		t.Errorf("still there: %+v", jobs)
	}
	b.measured()
	if h := readHistory(b.home, recordOf(b)); len(h.All) != 1 {
		t.Errorf("one run was noted as %+v", h.All)
	}

	// The containers are only starting when this one returns.
	write(t, filepath.Join(b.fakes, "docker"), "#!/bin/sh\n", 0o755)
	up := exec.Command(filepath.Join(b.home, "bin", "docker"), "compose", "up", "-d")
	up.Env, up.Dir = b.environ, b.fakes
	if err := up.Run(); err != nil {
		t.Fatal(err)
	}
	for range 50 {
		jobs := b.jobs()
		if len(jobs) != 1 {
			t.Fatalf("it lost its place: %+v", jobs)
		}
		time.Sleep(10 * time.Millisecond)
	}
	_ = os.Remove(b.queue.path(b.jobs()[0].Number)) // or its watcher stays a minute
}

func TestKillingTheCommandFreesThePlace(t *testing.T) {
	b := newBench(t, oneAtATime)
	cmd := b.npm("exec sleep 30")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	b.until("it runs", func() bool { jobs := b.jobs(); return len(jobs) == 1 && jobs[0].Used > 0 })
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	if status := cmd.ProcessState.Sys().(syscall.WaitStatus); !status.Signaled() || status.Signal() != syscall.SIGKILL {
		t.Errorf("ended with %v", cmd.ProcessState)
	}
	if jobs := b.jobs(); len(jobs) != 0 {
		t.Errorf("still there right after: %+v", jobs)
	}
}

func TestWhatACommandLeavesBehindDoesNotKeepThePlace(t *testing.T) {
	b := newBench(t, oneAtATime)
	cmd := b.npm("sleep 20 >/dev/null 2>&1 & echo $!")
	output, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = exec.Command("kill", strings.TrimSpace(string(output))).Run() }()
	b.until("the place is given back", func() bool { return len(b.jobs()) == 0 })
}

func TestJobsStartInOrderAndSayThatTheyWait(t *testing.T) {
	b := newBench(t, oneAtATime)
	order := filepath.Join(b.fakes, "order")
	var commands []*exec.Cmd
	var said [4]bytes.Buffer
	for i := range said {
		cmd := b.npm(fmt.Sprintf("echo %d >> %s; sleep 0.4", i, order))
		cmd.Stderr = &said[i]
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		commands = append(commands, cmd)
		b.until("it is in the queue", func() bool {
			raw, _ := os.ReadFile(filepath.Join(b.queue.dir, "next"))
			return string(raw) == fmt.Sprint(i+1)
		})
	}
	for _, cmd := range commands {
		if err := cmd.Wait(); err != nil {
			t.Error(err)
		}
	}
	if got := read(t, order); got != "0\n1\n2\n3\n" {
		t.Errorf("order: %q", got)
	}
	if text := said[2].String(); !strings.Contains(text, "npm test has NOT started yet") || !strings.Contains(text, "npm test starts now, after waiting") {
		t.Errorf("said %q", text)
	}
	if said[0].Len() > 0 {
		t.Errorf("the first one said %q", said[0].String())
	}
}

func TestInsideAJobNothingWaits(t *testing.T) {
	b := newBench(t, oneAtATime)
	write(t, filepath.Join(b.fakes, "go"), "#!/bin/sh\necho inner\n", 0o755)
	output, err := b.npm("go test ./...").CombinedOutput()
	if err != nil || string(output) != "inner\n" {
		t.Errorf("%v %q", err, output)
	}
}

func TestTheDeveloperDecides(t *testing.T) {
	b := newBench(t, oneAtATime)
	first := b.npm("sleep 20")
	first.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := first.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = syscall.Kill(-first.Process.Pid, syscall.SIGKILL); _ = first.Wait() }()
	b.until("the first one runs", func() bool { return len(b.jobs()) == 1 })
	var said bytes.Buffer
	cancelled, now, limited := b.npm("echo never"), b.npm("true"), b.npm("true")
	cancelled.Stdout, cancelled.Stderr = &said, &said
	for i, cmd := range []*exec.Cmd{cancelled, now, limited} {
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		b.until("it waits", func() bool { return len(b.jobs()) == i+2 })
	}
	numbers := b.jobs()
	// The last in line skips it.
	if err := b.queue.update(numbers[2].Number, func(j *Job) error { j.RunNow = true; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := now.Wait(); err != nil {
		t.Error("run now:", err)
	}
	if err := b.queue.update(numbers[1].Number, func(j *Job) error { j.Cancelled = true; return nil }); err != nil {
		t.Fatal(err)
	}
	if _ = cancelled.Wait(); cancelled.ProcessState.ExitCode() != 75 || strings.Contains(said.String(), "never") || !strings.Contains(said.String(), "cancelled") {
		t.Errorf("cancel: %v %q", cancelled.ProcessState, said.String())
	}
	// A changed limit reaches one that already waits.
	more := oneAtATime
	more.Jobs = 2
	if err := writeChanges(b.home, Changes{&more.KeepFree, &more.Jobs, &more.Disk, &more.Hold}); err != nil {
		t.Fatal(err)
	}
	if err := limited.Wait(); err != nil {
		t.Error("after the change:", err)
	}
}

func TestTurningItOffLetsEveryoneGo(t *testing.T) {
	b := newBench(t, oneAtATime)
	first := b.npm("exec sleep 20")
	if err := first.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = first.Process.Kill(); _ = first.Wait() }()
	b.until("the first one runs", func() bool { return len(b.jobs()) == 1 })
	second := b.npm("exit 3")
	if err := second.Start(); err != nil {
		t.Fatal(err)
	}
	b.until("the second one waits", func() bool { return len(b.jobs()) == 2 })
	if err := os.RemoveAll(filepath.Join(b.home, "bin")); err != nil {
		t.Fatal(err)
	}
	if _ = second.Wait(); second.ProcessState.ExitCode() != 3 {
		t.Error(second.ProcessState)
	}
}

func TestWithoutAQueueTheCommandRuns(t *testing.T) {
	b := newBench(t, oneAtATime)
	for name, spoil := range map[string]func(){
		"readable by others": func() { _ = os.Chmod(b.queue.dir, 0o755) },
		"a link":             func() { _ = os.Rename(b.queue.dir, b.queue.dir+"2"); _ = os.Symlink(b.queue.dir+"2", b.queue.dir) },
		"a file":             func() { _ = os.Remove(b.queue.dir); write(t, b.queue.dir, "", 0o600) },
	} {
		spoil()
		if output, err := b.npm("echo ran").CombinedOutput(); err != nil || string(output) != "ran\n" {
			t.Errorf("%s: %v %q", name, err, output)
		}
		_ = os.RemoveAll(b.queue.dir)
	}
}

func TestAMissingProgram(t *testing.T) {
	b := newBench(t, oneAtATime)
	cmd := exec.Command(filepath.Join(b.home, "bin", "docker"), "build", ".")
	// The stand-ins twice, once through a link: neither may find itself.
	link := filepath.Join(b.fakes, "link")
	if err := os.Symlink(filepath.Join(b.home, "bin"), link); err != nil {
		t.Fatal(err)
	}
	cmd.Env = append(b.environ, "PATH="+filepath.Join(b.home, "bin")+":"+link+":"+b.fakes)
	output, _ := cmd.CombinedOutput()
	if cmd.ProcessState.ExitCode() != 127 || string(output) != "docker: command not found\n" {
		t.Errorf("%v %q", cmd.ProcessState, output)
	}
}

func TestTheQueueForgetsWhatIsGone(t *testing.T) {
	b := newBench(t, oneAtATime)
	enter := func(j Job) (Job, *os.File) {
		j, file, err := b.queue.enter(j)
		if err != nil {
			t.Fatal(err)
		}
		return j, file
	}
	now := time.Now()
	_, waited := enter(Job{Name: "waited"})
	_, ran := enter(Job{Name: "ran", Record: "sandboxed", Started: now, Measured: run{Seconds: 3, Peak: 7}})
	_, settles := enter(Job{Name: "settles", Started: now, Until: now.Add(time.Minute)})
	// Codex's sandbox ends the watcher of this one, now and long ago.
	_, up := enter(Job{Name: "up", Started: now, Stays: true})
	longAgo, old := enter(Job{Name: "old", Started: now, Stays: true})
	silentOne, alive := enter(Job{Name: "silent"})
	defer func() { _ = alive.Close() }()
	if got := b.jobs(); len(got) != 6 || got[0].Number >= got[1].Number {
		t.Fatalf("%+v", got)
	}
	for _, file := range []*os.File{waited, ran, settles, up, old} {
		_ = file.Close()
	}
	past := now.Add(-time.Minute)
	for _, j := range []Job{silentOne, longAgo} {
		if err := os.Chtimes(b.queue.path(j.Number), past, past); err != nil {
			t.Fatal(err)
		}
	}
	if got := b.jobs(); len(got) != 2 || got[0].Name != "settles" || got[1].Name != "up" {
		t.Errorf("%+v", got)
	}
	if h := readHistory(b.home, "sandboxed"); len(h.All) != 1 || h.All[0].Peak != 7 {
		t.Errorf("the measurement is lost: %+v", h)
	}
	if err := b.queue.locked(func() error {
		if left := b.queue.jobs(now.Add(2 * time.Minute)); len(left) != 0 {
			t.Errorf("%+v", left)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(b.queue.path(silentOne.Number)); err != nil {
		t.Error("a job that is only stopped was thrown away")
	}
}

func TestTheHookFindsItsOwnStandIns(t *testing.T) {
	b := newBench(t, oneAtATime)
	out := filepath.Join(t.TempDir(), "env")
	cmd := exec.Command(filepath.Join(b.home, program), "gate", "hook")
	cmd.Env = append(b.environ, "CLAUDE_ENV_FILE="+out, "HOME=/nowhere", "XDG_DATA_HOME=/nowhere")
	if output, err := cmd.CombinedOutput(); err != nil || len(output) > 0 {
		t.Fatalf("%v %q", err, output)
	}
	if want := "export PATH='" + filepath.Join(b.home, "bin") + "':\"$PATH\"\n"; read(t, out) != want {
		t.Errorf("%q", read(t, out))
	}
}
