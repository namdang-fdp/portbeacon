// Package gate keeps a queue for the heavy commands of coding agents, so that
// they do not overload the machine together. Linux only: elsewhere it compiles
// and reports that it is not supported.
package gate

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
)

const (
	mib = 1 << 20
	gib = 1 << 30
)

// Limits belong to the developer. KeepFree is in bytes, Disk in percent of the
// time and Hold in minutes.
type Limits struct {
	KeepFree uint64  `json:"keepFree"`
	Jobs     int     `json:"jobs"`
	Disk     float64 `json:"disk"`
	Hold     int     `json:"hold"`
}

// Changes holds only what the developer changed. The rest follows the suggestion.
type Changes struct {
	KeepFree *uint64  `json:"keepFree,omitempty"`
	Jobs     *int     `json:"jobs,omitempty"`
	Disk     *float64 `json:"disk,omitempty"`
	Hold     *int     `json:"hold,omitempty"`
}

type Machine struct {
	RAM      uint64 `json:"ram"`
	Threads  int    `json:"threads"`
	HardDisk bool   `json:"hardDisk"`
}

// Suggest makes a first guess from the hardware.
func Suggest(m Machine) Limits {
	halves := math.Round(float64(m.RAM) * 0.15 / (gib / 2))
	keep := uint64(min(max(halves, 2), 16)) * (gib / 2)
	limits := Limits{KeepFree: keep, Disk: 30, Hold: 10}
	if m.HardDisk {
		limits.Disk = 15
	}
	limits.Jobs = max(1, min(m.Threads/4, int((m.RAM-min(keep, m.RAM))/(3*gib))))
	return limits
}

func (c Changes) Apply(l Limits) Limits {
	if c.KeepFree != nil {
		l.KeepFree = *c.KeepFree
	}
	if c.Jobs != nil {
		l.Jobs = *c.Jobs
	}
	if c.Disk != nil {
		l.Disk = *c.Disk
	}
	if c.Hold != nil {
		l.Hold = *c.Hold
	}
	return l
}

func (l Limits) Check(m Machine) error {
	switch {
	case l.KeepFree >= m.RAM:
		return fmt.Errorf("RAM to keep free must be less than the %.1f GiB this machine has", float64(m.RAM)/gib)
	case l.Jobs < 1:
		return errors.New("at least one job has to be allowed at once")
	case !(l.Disk > 0 && l.Disk <= 100):
		return errors.New("the disk limit must be above 0% and at most 100%, which turns it off")
	case l.Hold < 1:
		return errors.New("the longest hold must be at least one minute")
	}
	return nil
}

// readChanges returns no changes when the file is missing or damaged: a command
// must not fail over it.
func readChanges(home string) Changes {
	var c Changes
	raw, err := os.ReadFile(filepath.Join(home, "limits.json"))
	if err != nil || json.Unmarshal(raw, &c) != nil {
		return Changes{}
	}
	return c
}

func writeChanges(home string, c Changes) error {
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return replaceFile(filepath.Join(home, "limits.json"), raw, 0o600)
}

// replaceFile never leaves half a file behind.
func replaceFile(path string, content []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".portbeacon-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(file.Name()) }()
	_, err = file.Write(content)
	if err := errors.Join(err, file.Chmod(mode), file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
