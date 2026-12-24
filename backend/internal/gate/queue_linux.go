package gate

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// A waiting stand-in looks every half second. One that is stopped does not, and
// must not hold up the others.
const silent = 10 * time.Second

// queue is a folder both the window and every stand-in can write to, also from
// inside Codex's sandbox. A job is a file that its command keeps locked, so
// nothing depends on a PID, which means nothing outside a sandbox.
type queue struct {
	dir  string
	home string // where the measurements are kept
}

func queueFolder() string {
	if dir := os.Getenv("PORTBEACON_QUEUE"); dir != "" { // for tests
		return dir
	}
	return fmt.Sprintf("/tmp/portbeacon-%d", os.Getuid())
}

func openQueue(dir, home string) (*queue, error) {
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, err
	}
	// Anyone can create a folder in /tmp.
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if owner, ok := info.Sys().(*syscall.Stat_t); !ok || !info.IsDir() || info.Mode().Perm() != 0o700 || int(owner.Uid) != os.Getuid() {
		return nil, fmt.Errorf("%s is not a private folder of this user", dir)
	}
	return &queue{dir, home}, nil
}

// locked keeps all others out while fn runs. A holder that was stopped must not
// block everyone, so it gives up after two seconds.
func (q *queue) locked(fn func() error) error {
	file, err := os.OpenFile(filepath.Join(q.dir, "lock"), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	for end := time.Now().Add(2 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return fn()
		}
		if time.Now().After(end) {
			return fmt.Errorf("the queue is busy: %w", err)
		}
	}
}

func (q *queue) path(number int) string {
	return filepath.Join(q.dir, fmt.Sprintf("%08d.job", number))
}

// enter gives the job the next number. The returned file is locked: the job lives
// as long as someone keeps it open.
func (q *queue) enter(j Job) (Job, *os.File, error) {
	var file *os.File
	err := q.locked(func() error {
		counter := filepath.Join(q.dir, "next")
		raw, _ := os.ReadFile(counter)
		j.Number, _ = strconv.Atoi(strings.TrimSpace(string(raw)))
		for ; ; j.Number++ {
			var err error
			file, err = os.OpenFile(q.path(j.Number), os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
			if err == nil {
				break
			}
			if !errors.Is(err, fs.ErrExist) {
				return err
			}
		}
		return errors.Join(
			syscall.Flock(int(file.Fd()), syscall.LOCK_EX),
			os.WriteFile(counter, []byte(strconv.Itoa(j.Number+1)), 0o600),
			q.save(j))
	})
	return j, file, err
}

// save writes in place, because the lock belongs to this very file.
func (q *queue) save(j Job) error {
	raw, err := json.Marshal(j)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(q.path(j.Number), os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return err
	}
	_, err = file.Write(raw)
	return errors.Join(err, file.Close())
}

func (q *queue) update(number int, change func(*Job) error) error {
	return q.locked(func() error {
		raw, err := os.ReadFile(q.path(number))
		if err != nil {
			return err
		}
		var j Job
		if err := json.Unmarshal(raw, &j); err != nil {
			return err
		}
		if err := change(&j); err != nil {
			return err
		}
		return q.save(j)
	})
}

// jobs lists who waits and who runs, in the order they came, and clears away what
// is gone. Call it while the queue is locked.
func (q *queue) jobs(now time.Time) []Job {
	paths, _ := filepath.Glob(filepath.Join(q.dir, "*.job"))
	slices.Sort(paths)
	var found []Job
	for _, path := range paths {
		var j Job
		raw, err := os.ReadFile(path)
		readable := err == nil && json.Unmarshal(raw, &j) == nil
		alive := inUse(path)
		if !j.Until.IsZero() {
			alive = now.Before(j.Until)
		} else if info, err := os.Stat(path); err == nil && !alive && j.Stays && !j.Started.IsZero() {
			// Not left to the watcher, which may notice the end later than this or
			// have ended itself. It last wrote here about when the command ended.
			j.Until = info.ModTime().Add(settle)
			alive = now.Before(j.Until) && q.save(j) == nil
		}
		if alive {
			if info, err := os.Stat(path); readable && err == nil && (!j.Started.IsZero() || now.Sub(info.ModTime()) < silent) {
				found = append(found, j)
			}
			continue
		}
		// Codex's sandbox ends the watcher with the command, and cannot write the
		// record. The next one outside does it.
		if j.Measured.Seconds > 0 && j.remember(q.home) != nil && now.Sub(j.Started) < 24*time.Hour {
			continue
		}
		_ = os.Remove(path)
	}
	return found
}

func inUse(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = file.Close() }()
	return errors.Is(syscall.Flock(int(file.Fd()), syscall.LOCK_SH|syscall.LOCK_NB), syscall.EWOULDBLOCK)
}

// log keeps each decision with its reason, to correct the suggested limits from
// real use. It holds names, never arguments.
func (q *queue) log(j Job, event, reason string, now reading) {
	path := filepath.Join(q.dir, "log.jsonl")
	if info, err := os.Stat(path); err == nil && info.Size() > mib {
		_ = os.Rename(path, filepath.Join(q.dir, "log.old.jsonl"))
	}
	raw, err := json.Marshal(map[string]any{
		"at": time.Now(), "number": j.Number, "agent": j.Agent, "name": j.Name, "event": event, "reason": reason,
		"needs": j.Needs, "known": j.Known, "measured": j.Measured, "available": now.available, "diskWait": now.diskWait,
	})
	if err != nil {
		return
	}
	if file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
		_, _ = file.Write(append(raw, '\n'))
		_ = file.Close()
	}
}
