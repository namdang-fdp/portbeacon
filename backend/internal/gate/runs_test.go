package gate

import (
	"fmt"
	"testing"
)

func TestGuess(t *testing.T) {
	var h history
	if g := h.guess("a", 16*gib); g.known || g.needs != 2*gib || g.light {
		t.Errorf("never seen: %+v", g)
	}
	if g := h.guess("a", 128*gib); g.needs != 4*gib {
		t.Errorf("never seen, large machine: %+v", g)
	}
	h.add("a", run{Seconds: 60, Peak: 3 * gib, Disk: true})
	for range remembered - 1 {
		h.add("a", run{Seconds: 1, Peak: 50 * mib})
	}
	if g := h.guess("a", 16*gib); !g.known || g.needs != 3*gib || !g.disk || g.light {
		t.Errorf("one heavy run among light ones: %+v", g)
	}
	if g := h.guess("b", 16*gib); !g.known || g.needs != 3*gib || g.light {
		t.Errorf("other arguments: %+v", g)
	}
	h.add("a", run{Seconds: 1, Peak: 50 * mib})
	if g := h.guess("a", 16*gib); g.needs != 50*mib || g.disk || !g.light {
		t.Errorf("light from now on: %+v", g)
	}
	if g := h.guess("b", 16*gib); g.light {
		t.Error("light with arguments that were never seen")
	}
	for _, heavy := range []run{{Seconds: 10}, {Peak: 300 * mib}, {Disk: true}} {
		if heavy.light() {
			t.Errorf("%+v is light", heavy)
		}
	}
}

func TestHistoryIsKeptAndDoesNotGrowForever(t *testing.T) {
	home := t.TempDir()
	for i := range 80 {
		job := Job{Name: "npm test", Record: "r", Argument: fmt.Sprint(i), Measured: run{Seconds: float64(i)}}
		if err := job.remember(home); err != nil {
			t.Fatal(err)
		}
	}
	h := readHistory(home, "r")
	if len(h.All) != remembered || len(h.Same) != 50 || h.Same[49].Arguments != "79" || h.Name != "npm test" {
		t.Errorf("%d runs, %d arguments", len(h.All), len(h.Same))
	}
}
