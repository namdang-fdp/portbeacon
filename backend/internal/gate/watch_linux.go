package gate

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/namdang-fdp/portbeacon/backend/internal/host"
	"github.com/shirou/gopsutil/v4/net"
	"github.com/shirou/gopsutil/v4/process"
)

// watched is one command that is about to run. Job.Number is not used for a light
// one, which has no place in the queue.
type watched struct {
	PID   int       `json:"pid"`
	Home  string    `json:"home"`
	Queue string    `json:"queue"`
	Job   Job       `json:"job"`
	Began time.Time `json:"began"`
}

// The containers fill their memory after "docker compose up" has returned.
const settle = time.Minute

// watch follows the command until it ends, notes what it uses and gives its place
// back. The command does not depend on it: without a watcher the place is free as
// soon as the lock is.
func watch(raw string) error {
	var w watched
	if err := json.Unmarshal([]byte(raw), &w); err != nil {
		return err
	}
	q, err := openQueue(w.Queue, w.Home)
	if err != nil {
		return err
	}
	queued := !w.Job.Started.IsZero()
	// Docker and the Gradle daemon do the work in processes that are not the
	// command's own. Only the machine's free memory shows it.
	elsewhere := strings.HasPrefix(w.Job.Name, "docker") || strings.HasPrefix(w.Job.Name, "gradle")
	free := readNow().available
	_, stalled := diskStall()
	alone, listening, look := true, time.Time{}, w.Began.Add(5*time.Second)
	var measured run
	sample := func(tree []int, seconds float64) error {
		at := time.Now()
		var used uint64
		for _, pid := range tree {
			memory, _, _ := host.Footprint(context.Background(), &process.Process{Pid: int32(pid)})
			used += memory
		}
		measured.Seconds = seconds
		if at.After(look) {
			look = at.Add(5 * time.Second)
			if !listens(tree) {
				listening = time.Time{}
			} else if listening.IsZero() {
				listening = at
			}
		}
		return q.locked(func() error {
			for _, other := range q.jobs(at) {
				alone = alone && (other.Started.IsZero() || other.Number == w.Job.Number && queued)
			}
			if now := readNow().available; alone && elsewhere && free > now {
				used = max(used, free-now)
			}
			measured.Peak = max(measured.Peak, used)
			if _, total := diskStall(); alone {
				waited := total - stalled
				measured.Disk = waited > time.Second && waited > at.Sub(w.Began)/5
			}
			if !queued {
				return nil
			}
			raw, err := os.ReadFile(q.path(w.Job.Number))
			if err != nil || json.Unmarshal(raw, &w.Job) != nil {
				return err
			}
			w.Job.Used, w.Job.Measured = used, measured
			w.Job.Serving = !listening.IsZero() && at.Sub(listening) >= 30*time.Second
			return q.save(w.Job)
		})
	}
	began := startOf(w.PID)
	for next := time.Now(); began != "" && startOf(w.PID) == began; time.Sleep(200 * time.Millisecond) {
		if time.Now().Before(next) {
			continue
		}
		next = time.Now().Add(time.Second)
		if err := sample(tree(w.PID), time.Since(w.Began).Seconds()); err != nil && queued && startOf(w.PID) == began {
			return err // the job was cleared away
		}
	}
	measured.Seconds = max(time.Since(w.Began).Seconds(), 0.001)
	if w.Job.Stays && queued {
		seconds := measured.Seconds
		// A little shorter, so that nobody clears the job away before this ends.
		for until := time.Now().Add(settle - 3*time.Second); time.Now().Before(until); {
			time.Sleep(time.Second)
			if err := sample(nil, seconds); err != nil {
				return err
			}
		}
	}
	return q.locked(func() error {
		noted := w.Job.Measured.Seconds > 0
		w.Job.Measured = measured
		if queued {
			q.log(w.Job, "ends", "", readNow())
			if os.Remove(q.path(w.Job.Number)) != nil && noted {
				return nil // someone else cleared it away, and noted what it held
			}
		}
		return w.Job.remember(w.Home)
	})
}

// startOf identifies a process together with its PID, and is empty when it ended.
func startOf(pid int) string {
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return ""
	}
	// The name in brackets can hold anything, also spaces and brackets.
	fields := strings.Fields(string(raw[strings.LastIndexByte(string(raw), ')')+1:]))
	if len(fields) < 20 || fields[0] == "Z" || fields[0] == "X" {
		return ""
	}
	return fields[19]
}

func tree(root int) []int {
	found := []int{root}
	for i := 0; i < len(found); i++ {
		lists, _ := filepath.Glob(fmt.Sprintf("/proc/%d/task/*/children", found[i]))
		for _, list := range lists {
			raw, _ := os.ReadFile(list)
			for _, word := range strings.Fields(string(raw)) {
				if pid, err := strconv.Atoi(word); err == nil {
					found = append(found, pid)
				}
			}
		}
	}
	return found
}

func listens(tree []int) bool {
	for _, pid := range tree {
		connections, _ := net.ConnectionsPidWithContext(context.Background(), "tcp", int32(pid))
		for _, connection := range connections {
			if connection.Status == "LISTEN" {
				return true
			}
		}
	}
	return false
}
