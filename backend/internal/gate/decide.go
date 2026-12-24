package gate

import "time"

// Job is one heavy command, waiting or running. It never holds the arguments.
type Job struct {
	Number    int       `json:"number"`
	Agent     string    `json:"agent"`
	Folder    string    `json:"folder"`
	Name      string    `json:"name"`
	Needs     uint64    `json:"needs"`
	Known     bool      `json:"known"`
	LoadsDisk bool      `json:"loadsDisk"`
	Came      time.Time `json:"came"`
	Started   time.Time `json:"started,omitzero"`
	Stays     bool      `json:"stays"`          // keeps its place for a while after the command ended
	Until     time.Time `json:"until,omitzero"` // and this long
	Serving   bool      `json:"serving"`        // has listened on a port for a while
	RunNow    bool      `json:"runNow"`
	Cancelled bool      `json:"cancelled"`
	Reason    string    `json:"reason"` // why it waits

	Record   string `json:"record"`   // the file its measurements go to
	Argument string `json:"argument"` // hash of its arguments
	Used     uint64 `json:"used"`
	Measured run    `json:"measured"`
}

// counts tells whether a job still takes a place.
func (j Job) counts(now time.Time, l Limits) bool {
	return !j.Started.IsZero() && !j.Serving && now.Sub(j.Started) < time.Duration(l.Hold)*time.Minute
}

type reading struct {
	available uint64
	diskWait  float64
}

// decide tells whether the first job in line may start beside the running ones,
// and otherwise what is short.
func decide(next Job, running []Job, now reading, l Limits) (bool, string) {
	// One command alone always runs. Otherwise a large one could block all others
	// for good.
	if next.RunNow || len(running) == 0 {
		return true, ""
	}
	if len(running) >= l.Jobs {
		return false, "jobs"
	}
	if !next.Known && len(running) > 1 {
		return false, "unknown"
	}
	needed := next.Needs + l.KeepFree
	for _, job := range running {
		if job.Needs > job.Used {
			needed += job.Needs - job.Used
		}
		if job.LoadsDisk && next.LoadsDisk {
			return false, "disk"
		}
	}
	if needed > now.available {
		return false, "memory"
	}
	if l.Disk < 100 && now.diskWait >= l.Disk {
		return false, "disk"
	}
	return true, ""
}
