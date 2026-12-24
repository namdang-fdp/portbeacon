package gate

import (
	"testing"
	"time"
)

func TestSuggest(t *testing.T) {
	for _, test := range []struct {
		m    Machine
		want Limits
	}{
		{Machine{8 * gib, 8, false}, Limits{1 * gib, 2, 30, 10}},
		{Machine{29 * gib / 2, 16, false}, Limits{2 * gib, 4, 30, 10}},
		{Machine{64 * gib, 32, false}, Limits{8 * gib, 8, 30, 10}},
		{Machine{16 * gib, 8, true}, Limits{5 * gib / 2, 2, 15, 10}},
		{Machine{2 * gib, 2, false}, Limits{1 * gib, 1, 30, 10}},
	} {
		got := Suggest(test.m)
		if got != test.want {
			t.Errorf("%+v: %+v, want %+v", test.m, got, test.want)
		}
		if err := got.Check(test.m); err != nil {
			t.Errorf("%+v: the suggestion is refused: %v", test.m, err)
		}
	}
}

func TestChangedLimitsAreCheckedAndKept(t *testing.T) {
	m := Machine{16 * gib, 8, false}
	jobs, home := 6, t.TempDir()
	if err := writeChanges(home, Changes{Jobs: &jobs}); err != nil {
		t.Fatal(err)
	}
	got := readChanges(home).Apply(Suggest(m))
	if got.Jobs != 6 || got.KeepFree != Suggest(m).KeepFree {
		t.Errorf("read back %+v", got)
	}
	for name, l := range map[string]Limits{
		"all RAM": {16 * gib, 2, 30, 10}, "no jobs": {gib, 0, 30, 10}, "no hold": {gib, 2, 30, 0},
		"no disk": {gib, 2, 0, 10}, "too much disk": {gib, 2, 101, 10},
	} {
		if l.Check(m) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestDecide(t *testing.T) {
	limits := Limits{KeepFree: 2 * gib, Jobs: 3, Disk: 30, Hold: 10}
	known := func(needs uint64) Job { return Job{Needs: needs, Known: true} }
	started := func(needs, used uint64) Job { return Job{Needs: needs, Used: used, Known: true} }
	disk := Job{Needs: 0, Known: true, LoadsDisk: true}
	for name, test := range map[string]struct {
		next    Job
		running []Job
		now     reading
		reason  string
	}{
		"alone, far too large":        {known(50 * gib), nil, reading{gib, 90}, ""},
		"fits exactly":                {known(3 * gib), []Job{started(0, 0)}, reading{5 * gib, 0}, ""},
		"one byte short":              {known(3*gib + 1), []Job{started(0, 0)}, reading{5 * gib, 0}, "memory"},
		"the running one still grows": {known(gib), []Job{started(4*gib, gib)}, reading{6*gib - 1, 0}, "memory"},
		"the running one has grown":   {known(gib), []Job{started(4*gib, 5*gib)}, reading{3 * gib, 0}, ""},
		"last place":                  {known(0), []Job{{}, {}}, reading{9 * gib, 0}, ""},
		"no place":                    {known(0), []Job{{}, {}, {}}, reading{9 * gib, 0}, "jobs"},
		"disk just below the limit":   {known(0), []Job{{}}, reading{9 * gib, 29.9}, ""},
		"disk at the limit":           {known(0), []Job{{}}, reading{9 * gib, 30}, "disk"},
		"two that load the disk":      {disk, []Job{disk}, reading{9 * gib, 0}, "disk"},
		"one that loads the disk":     {disk, []Job{{}}, reading{9 * gib, 0}, ""},
		"unknown beside one":          {Job{Needs: gib}, []Job{{}}, reading{9 * gib, 0}, ""},
		"unknown beside two":          {Job{Needs: gib}, []Job{{}, {}}, reading{9 * gib, 0}, "unknown"},
		"the developer said run now":  {Job{Needs: 9 * gib, RunNow: true}, []Job{{}, {}, {}}, reading{0, 99}, ""},
	} {
		if start, reason := decide(test.next, test.running, test.now, limits); reason != test.reason || start != (reason == "") {
			t.Errorf("%s: %t %q, want %q", name, start, reason, test.reason)
		}
	}
	limits.Disk = 100
	if start, _ := decide(known(0), []Job{{}}, reading{9 * gib, 100}, limits); !start {
		t.Error("a disk limit of 100% still holds a job back")
	}
}

func TestAJobGivesItsPlaceBack(t *testing.T) {
	now, limits := time.Now(), Limits{Hold: 10}
	for name, test := range map[string]struct {
		job  Job
		want bool
	}{
		"waiting":           {Job{}, false},
		"running":           {Job{Started: now.Add(-9 * time.Minute)}, true},
		"held for too long": {Job{Started: now.Add(-10 * time.Minute)}, false},
		"a server":          {Job{Started: now.Add(-time.Minute), Serving: true}, false},
	} {
		if got := test.job.counts(now, limits); got != test.want {
			t.Errorf("%s: %t", name, got)
		}
	}
}
