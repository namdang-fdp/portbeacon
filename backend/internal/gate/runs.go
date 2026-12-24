package gate

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

const remembered = 10

type run struct {
	Seconds float64 `json:"seconds"`
	Peak    uint64  `json:"peak"`
	Disk    bool    `json:"disk"` // it kept something waiting for the disk
}

func (r run) light() bool { return r.Peak < 300*mib && r.Seconds < 10 && !r.Disk }

type sameArguments struct {
	Arguments string `json:"arguments"`
	Runs      []run  `json:"runs"`
}

// history is what one command did in one repository, the latest arguments last.
type history struct {
	Name string          `json:"name"`
	All  []run           `json:"all"`
	Same []sameArguments `json:"same"`
}

type guess struct {
	needs              uint64
	known, disk, light bool
}

// guess takes the worst of the last runs with the same arguments, else of the
// command's last runs. Agents repeat a command while it fails early or is
// cached, so a few quick runs must not make it look light.
func (h history) guess(arguments string, ram uint64) guess {
	runs, light := h.All, false
	for _, same := range h.Same {
		if same.Arguments == arguments {
			runs, light = same.Runs, true
		}
	}
	if len(runs) == 0 {
		return guess{needs: min(max(ram/8, gib), 4*gib)}
	}
	worst := guess{known: true, light: light}
	for _, r := range runs {
		worst.needs = max(worst.needs, r.Peak)
		worst.disk = worst.disk || r.Disk
		worst.light = worst.light && r.light()
	}
	return worst
}

func (h *history) add(arguments string, r run) {
	h.All = last(append(h.All, r), remembered)
	same := sameArguments{Arguments: arguments}
	for i, s := range h.Same {
		if s.Arguments == arguments {
			same = s
			h.Same = append(h.Same[:i], h.Same[i+1:]...)
			break
		}
	}
	same.Runs = last(append(same.Runs, r), remembered)
	h.Same = last(append(h.Same, same), 50)
}

func last[T any](list []T, n int) []T { return list[max(0, len(list)-n):] }

func hash(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:12])
}

func recordPath(home, record string) string {
	return filepath.Join(home, "runs", filepath.Base(record)+".json")
}

func readHistory(home, record string) history {
	var h history
	raw, err := os.ReadFile(recordPath(home, record))
	if err != nil || json.Unmarshal(raw, &h) != nil {
		return history{}
	}
	return h
}

func (j Job) remember(home string) error {
	h := readHistory(home, j.Record)
	h.Name = j.Name
	h.add(j.Argument, j.Measured)
	raw, err := json.Marshal(h)
	if err != nil {
		return err
	}
	return replaceFile(recordPath(home, j.Record), raw, 0o600)
}
