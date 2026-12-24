package gate

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const usage = `Queue heavy commands from coding agents.

  portbeacon-core gate on [--yes]   connect Claude Code and Codex
  portbeacon-core gate off          disconnect them and put their files back
  portbeacon-core gate status       show who is connected, runs and waits
  portbeacon-core gate set <limit> <value | suggested>
      keep-free <GiB>   RAM to keep free
      jobs <count>      jobs at once
      disk <percent>    disk limit, 100 turns it off
      hold <minutes>    longest hold
`

// Main acts as a stand-in or runs a gate command. It returns false when this
// process was started to serve the window.
func Main(args []string) (code int, handled bool) {
	if slices.Contains(Programs, filepath.Base(args[0])) {
		return StandIn(args), true
	}
	if len(args) < 2 || args[1] != "gate" {
		return 0, false
	}
	if err := command(args[2:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "portbeacon:", err)
		return 1, true
	}
	return 0, true
}

func command(args []string, in io.Reader, out io.Writer) error {
	s, err := thisUser()
	if err != nil {
		return err
	}
	switch name := append(args, "")[0]; {
	case name == "watch" && len(args) == 2:
		return detached("watching", args[1]).Start()
	case name == "watching" && len(args) == 2:
		return watch(args[1])
	case name == "hook":
		// The session can have other folders set than the shell that turned this on.
		self, err := os.Executable()
		if err != nil {
			return err
		}
		s.home = filepath.Dir(self)
		return s.hook()
	case name == "on":
		return turnOnAfterYes(s, slices.Contains(args, "--yes"), in, out)
	case name == "off":
		if err := s.turnOff(); err != nil {
			return err
		}
		_, err = fmt.Fprintln(out, "The queue is off. The files of Claude Code and Codex are as they were.")
		return err
	case name == "status":
		state, err := Read()
		if err != nil {
			return err
		}
		_, err = io.WriteString(out, state.describe(time.Now()))
		return err
	case name == "set" && len(args) == 3:
		changes, err := readChanges(s.home).with(args[1], args[2])
		if err != nil {
			return err
		}
		return Change(changes)
	}
	_, err = io.WriteString(out, usage)
	return err
}

func turnOnAfterYes(s setup, yes bool, in io.Reader, out io.Writer) error {
	var text strings.Builder
	text.WriteString("Heavy commands that Claude Code and Codex start will wait when this machine is busy.\n")
	for _, c := range s.connections() {
		switch {
		case c.Problem != "":
			fmt.Fprintf(&text, "\n%s cannot be connected: %s\n", c.Agent, c.Problem)
		case !c.Connected:
			fmt.Fprintf(&text, "\n%s: this is added to %s\n  %s\n", c.Agent, c.Path, c.Adds)
		}
	}
	if !yes {
		text.WriteString("\nContinue? [y/N] ")
	}
	if _, err := io.WriteString(out, text.String()); err != nil {
		return err
	}
	if !yes {
		answer, _ := bufio.NewReader(in).ReadString('\n')
		if answer = strings.ToLower(strings.TrimSpace(answer)); answer != "y" && answer != "yes" {
			return errors.New("nothing was changed")
		}
	}
	if err := s.turnOn(os.Getenv("PATH")); err != nil {
		return err
	}
	_, err := fmt.Fprintln(out, "The queue is on. It applies to Claude sessions started from now on, and to the next command of Codex.")
	return err
}

func (c Changes) with(limit, value string) (Changes, error) {
	number, err := strconv.ParseFloat(value, 64)
	follow := value == "suggested"
	if err != nil && !follow || !(number >= 0 && number <= 1e6) {
		return c, fmt.Errorf("%q is not a number, nor \"suggested\"", value)
	}
	count := int(number)
	whole := follow || float64(count) == number
	switch limit {
	case "keep-free":
		c.KeepFree = nil
		if bytes := uint64(number * gib); !follow {
			c.KeepFree = &bytes
		}
		return c, nil
	case "disk":
		c.Disk = nil
		if !follow {
			c.Disk = &number
		}
		return c, nil
	case "jobs":
		c.Jobs = nil
		if !follow {
			c.Jobs = &count
		}
	case "hold":
		c.Hold = nil
		if !follow {
			c.Hold = &count
		}
	default:
		return c, fmt.Errorf("unknown limit %q", limit)
	}
	if !whole {
		return c, fmt.Errorf("%s takes a whole number", limit)
	}
	return c, nil
}

func (s State) describe(now time.Time) string {
	var text strings.Builder
	fmt.Fprintf(&text, "Queue: %s\n", map[bool]string{true: "on", false: "off"}[s.On])
	for _, c := range s.Connections {
		state := "not connected"
		if c.Connected {
			state = "connected"
		}
		if c.Problem != "" {
			state = c.Problem
		}
		fmt.Fprintf(&text, "  %-15s %s  %s\n", c.Agent, state, c.Path)
	}
	fmt.Fprintf(&text, "\nLimits (suggested for %d threads and %.1f GiB of RAM)\n", s.Machine.Threads, float64(s.Machine.RAM)/gib)
	fmt.Fprintf(&text, "  RAM to keep free  %.1f GiB (%.1f)\n", float64(s.Limits.KeepFree)/gib, float64(s.Suggested.KeepFree)/gib)
	fmt.Fprintf(&text, "  Jobs at once      %d (%d)\n", s.Limits.Jobs, s.Suggested.Jobs)
	fmt.Fprintf(&text, "  Disk limit        %.0f%% (%.0f%%)\n", s.Limits.Disk, s.Suggested.Disk)
	fmt.Fprintf(&text, "  Longest hold      %d min (%d min)\n", s.Limits.Hold, s.Suggested.Hold)
	fmt.Fprintf(&text, "\nNow: %.1f GiB available, waiting for the disk %.0f%% of the time\n", float64(s.Available)/gib, s.DiskWait)
	for _, job := range s.Jobs {
		state, since := "running", job.Started
		if job.Started.IsZero() {
			state, since = "waiting: "+job.Reason, job.Came
		}
		fmt.Fprintf(&text, "  %d  %-24s %-8s %-18s %s  %s\n", job.Number, job.Name, job.Agent, state, minutes(now.Sub(since)), job.Folder)
	}
	return text.String()
}
