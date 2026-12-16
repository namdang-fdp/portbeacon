package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/namdang-fdp/portbeacon/backend/internal/ports"
)

func TestHistorySurvivesFailedScans(t *testing.T) {
	app := New(context.Background())
	at := time.Now()
	row := func(pid int32, startedAt int64) ports.Listener {
		return ports.Listener{Address: "::1", Port: 4321, PID: pid, Owner: &ports.Owner{StartedAt: startedAt}}
	}
	app.record([]ports.Listener{row(123, 1)}, nil, at)
	app.record(nil, errors.New("sampling failed"), at)
	if len(app.history) != 0 || len(app.snapshot.Listeners) != 1 || app.snapshot.Error == "" {
		t.Fatalf("a failed scan changed the last good snapshot: %+v", app.snapshot)
	}
	app.record([]ports.Listener{row(123, 2)}, nil, at.Add(time.Second))
	app.record(nil, nil, at.Add(2*time.Second))
	app.record([]ports.Listener{row(456, 3)}, nil, at.Add(3*time.Second))
	if len(app.history) != 3 {
		t.Fatalf("want three changes, got %+v", app.history)
	}
	for i, want := range []string{"takeover", "closed", "opened"} {
		if app.history[i].Kind != want {
			t.Fatalf("change %d: got %+v, want %s", i, app.history[i], want)
		}
	}
}
