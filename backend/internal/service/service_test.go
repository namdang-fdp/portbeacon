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
	row := func(pid int32, startedAt int64, name string) ports.Listener {
		return ports.Listener{Address: "::1", Port: 4321, PID: pid, Owner: &ports.Owner{StartedAt: startedAt, Name: name}}
	}
	app.record([]ports.Listener{row(123, 1, "node")}, nil, at)
	app.record(nil, errors.New("sampling failed"), at)
	if len(app.history) != 0 || len(app.snapshot.Listeners) != 1 || app.snapshot.Error == "" {
		t.Fatalf("a failed scan changed the last good snapshot: %+v", app.snapshot)
	}
	app.record([]ports.Listener{row(123, 2, "python")}, nil, at.Add(time.Second))
	app.record(nil, nil, at.Add(2*time.Second))
	app.record([]ports.Listener{row(456, 3, "node")}, nil, at.Add(3*time.Second))
	app.record([]ports.Listener{row(457, 4, "node")}, nil, at.Add(4*time.Second))
	if len(app.history) != 5 {
		t.Fatalf("want five changes, got %+v", app.history)
	}
	for i, want := range []string{"takeover", "closed", "opened", "closed", "opened"} {
		if app.history[i].Kind != want {
			t.Fatalf("change %d: got %+v, want %s", i, app.history[i], want)
		}
	}
}
