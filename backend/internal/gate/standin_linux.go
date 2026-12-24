package gate

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"syscall"
	"time"

	"github.com/namdang-fdp/portbeacon/backend/internal/projects"
)

const (
	program = "portbeacon-core"
	// held tells the commands inside a job that they already have a place.
	held           = "PORTBEACON_JOB"
	exitCancelled  = 75
	exitNotFound   = 127
	exitNotStarted = 126
)

// StandIn runs under the name of a program such as npm. It waits until there is
// room and then becomes the real program, so that the exit code, signals, input
// and output are the real ones. It returns only when it cannot do that.
func StandIn(args []string) int {
	name := filepath.Base(args[0])
	path := realProgram(name, os.Getenv("PATH"))
	if path == "" {
		fmt.Fprintf(os.Stderr, "%s: command not found\n", name)
		return exitNotFound
	}
	if wait(name, args[1:]) {
		fmt.Fprintf(os.Stderr, "[portbeacon] The developer cancelled this command before it started. Do not run it again, ask what to do instead.\n")
		return exitCancelled
	}
	argv := append([]string{args[0]}, args[1:]...)
	if filepath.Base(args[0]) != args[0] {
		argv[0] = path
	}
	err := syscall.Exec(path, argv, os.Environ())
	if errors.Is(err, syscall.ENOEXEC) {
		// A script without a first line that names its shell.
		err = syscall.Exec("/bin/sh", append([]string{"sh", path}, args[1:]...), os.Environ())
	}
	fmt.Fprintf(os.Stderr, "%s: %v\n", path, err)
	return exitNotStarted
}

// realProgram searches like a shell does, but passes over every stand-in.
func realProgram(name, path string) string {
	for _, folder := range filepath.SplitList(path) {
		candidate := filepath.Join(folder, name)
		if folder == "" {
			candidate = "./" + name
		}
		info, err := os.Stat(candidate)
		if err != nil || !info.Mode().IsRegular() || info.Mode()&0o111 == 0 || standsIn(candidate) {
			continue
		}
		return candidate
	}
	return ""
}

func standsIn(path string) bool {
	target, err := filepath.EvalSymlinks(path)
	return err == nil && filepath.Base(target) == program
}

// wait returns when the command may start, true if the developer cancelled it.
// Whatever goes wrong in here, the command runs.
func wait(name string, args []string) (cancelled bool) {
	defer func() {
		if recover() != nil {
			cancelled = false
		}
	}()
	if os.Getenv(held) != "" {
		return false
	}
	label, heavy := kind(name, args)
	if !heavy {
		return false
	}
	self, err := os.Executable()
	if err != nil {
		return false
	}
	home := filepath.Dir(self)
	folder, err := os.Getwd()
	if err != nil {
		return false
	}
	machine := readMachine()
	common, top := projects.Repository(folder)
	inside, _ := filepath.Rel(top, folder)
	job := Job{
		Agent: agent(), Folder: folder, Name: label, Came: time.Now(),
		Record: hash(common, label), Argument: hash(append([]string{inside}, args...)...),
	}
	expected := readHistory(home, job.Record).guess(job.Argument, machine.RAM)
	job.Needs, job.Known, job.LoadsDisk = expected.needs, expected.known, expected.disk
	seen := watched{
		PID: os.Getpid(), Home: home, Queue: queueFolder(), Job: job, Began: time.Now(),
		Stays: label == "docker compose up" && slices.ContainsFunc(args, func(arg string) bool {
			return arg == "-d" || arg == "--detach" || arg == "--wait"
		}),
	}
	q, err := openQueue(seen.Queue, home)
	if err != nil {
		return false
	}
	if expected.light {
		_ = seen.start()
		_ = os.Setenv(held, "light")
		return false
	}
	job, file, err := q.enter(job)
	if err != nil {
		return false
	}
	job, cancelled = q.turn(job, machine)
	if cancelled {
		_ = os.Remove(q.path(job.Number))
		return true
	}
	// The watcher starts before the lock can be inherited: only the command and
	// what it starts may keep the place.
	seen.Job, seen.Began = job, time.Now()
	_ = seen.start()
	if err := inheritable(file); err != nil {
		return false
	}
	_ = os.Setenv(held, fmt.Sprint(job.Number))
	return false
}

func agent() string {
	switch {
	case os.Getenv("CODEX_THREAD_ID") != "":
		return "Codex"
	case os.Getenv("CLAUDECODE") != "":
		return "Claude"
	}
	return ""
}

// inheritable hands the lock to the real command. A low number could be one that
// the caller gave a meaning.
func inheritable(file *os.File) error {
	_, _, err := syscall.Syscall(syscall.SYS_FCNTL, file.Fd(), syscall.F_DUPFD, 100)
	if err != 0 {
		return err
	}
	return nil
}

// turn waits until the job may start. It reads the limits every time, so a change
// also reaches those that already wait.
func (q *queue) turn(job Job, m Machine) (started Job, cancelled bool) {
	suggested := Suggest(m)
	var told time.Time
	for {
		limits := readChanges(q.home).Apply(suggested)
		now, at := readNow(), time.Now()
		start, place, reason := false, 0, ""
		err := q.locked(func() error {
			// After a suspend everyone looks silent. This one is not.
			if err := os.Chtimes(q.path(job.Number), at, at); err != nil {
				return err
			}
			var waiting, running []Job
			mine := false
			for _, other := range q.jobs(at) {
				switch {
				case other.Number == job.Number:
					job, mine = other, true
					waiting = append(waiting, other)
				case other.Started.IsZero():
					waiting = append(waiting, other)
				case other.counts(at, limits):
					running = append(running, other)
				}
			}
			if !mine {
				return errors.New("this job is not in the queue any more")
			}
			if job.Cancelled {
				q.log(job, "cancelled", "", now)
				return nil
			}
			place = 1 + slices.IndexFunc(waiting, func(j Job) bool { return j.Number == job.Number })
			reason = "line"
			if place == 1 || job.RunNow {
				start, reason = decide(job, running, now, limits)
			}
			if start {
				job.Started, job.Reason = at, ""
				q.log(job, "starts", "", now)
				return q.save(job)
			}
			if job.Reason != reason {
				q.log(job, "waits", reason, now)
			}
			job.Reason = reason
			return q.save(job) // also shows that this one is still here
		})
		if job.Cancelled && err == nil {
			return job, true
		}
		// Turned off meanwhile, or the queue is broken: nothing may hold it back.
		if _, off := os.Stat(filepath.Join(q.home, "bin")); start || err != nil || off != nil {
			if !told.IsZero() {
				fmt.Fprintf(os.Stderr, "[portbeacon] %s starts now, after waiting %s.\n", job.Name, minutes(at.Sub(job.Came)))
			}
			return job, false
		}
		if at.Sub(told) >= time.Minute {
			told = at
			needs := ""
			if job.Known {
				needs = " and needs about " + size(job.Needs)
			}
			fmt.Fprintf(os.Stderr, "[portbeacon] %s has NOT started yet: the machine is busy. It is number %d in line%s. It starts by itself. Keep waiting, and do not run it again.\n", job.Name, place, needs)
		}
		time.Sleep(500 * time.Millisecond)
	}
}

func minutes(d time.Duration) string {
	d = d.Round(time.Second)
	if d < time.Minute {
		return fmt.Sprintf("%d s", d/time.Second)
	}
	return fmt.Sprintf("%d min %d s", d/time.Minute, d%time.Minute/time.Second)
}

func size(bytes uint64) string {
	if bytes < gib {
		return fmt.Sprintf("%d MB", max(bytes/mib, 1))
	}
	return fmt.Sprintf("%.1f GB", float64(bytes)/gib)
}

// start runs the watcher as a process of its own that belongs to nobody, so the
// command has no child it does not know, and with no output, so nobody waits for it.
func (w watched) start() error {
	raw, err := json.Marshal(w)
	if err != nil {
		return err
	}
	return detached("watch", string(raw)).Run()
}

func detached(args ...string) *exec.Cmd {
	cmd := exec.Command("/proc/self/exe", append([]string{"gate"}, args...)...)
	cmd.Dir = "/"
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd
}
