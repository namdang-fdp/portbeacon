package ports

import (
	"context"
	stdnet "net"
	"testing"
	"time"

	"github.com/shirou/gopsutil/v4/net"
)

func TestAssembleFiltersDeduplicatesAndFindsFamily(t *testing.T) {
	socket := func(address string, port uint32, pid int32, status string) net.ConnectionStat {
		return net.ConnectionStat{Laddr: net.Addr{IP: address, Port: port}, Pid: pid, Status: status}
	}
	rows := assemble(context.Background(), []net.ConnectionStat{
		socket("::", 9000, 20, "LISTEN"),
		socket("127.0.0.1", 8000, 10, "LISTEN"),
		socket("::", 9000, 20, "LISTEN"),
		socket("127.0.0.1", 8000, 30, "ESTABLISHED"),
		socket("127.0.0.1", 7000, 0, "LISTEN"),
	}, func(_ context.Context, pid int32) *Owner {
		owner := &Owner{PID: pid, Family: pid}
		if pid == 20 {
			owner.Parent = 10
		}
		return owner
	})
	if len(rows) != 3 || rows[0].Owner != nil || rows[1].Port != 8000 || rows[2].Owner.Family != 10 {
		t.Fatalf("unexpected snapshot: %+v", rows)
	}
}

func TestReadFindsRealListener(t *testing.T) {
	listener, err := stdnet.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	port := uint32(listener.Addr().(*stdnet.TCPAddr).Port)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	rows, err := Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.Port == port && row.Address == "127.0.0.1" {
			return
		}
	}
	t.Fatalf("listener 127.0.0.1:%d missing (%d listeners)", port, len(rows))
}
