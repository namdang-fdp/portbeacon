package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/namdang-fdp/portbeacon/backend/internal/service"
)

func TestServeKeepsRequestIDsAndRepliesToFailures(t *testing.T) {
	input := strings.NewReader("{\"id\":3,\"method\":\"health\"}\n{\"id\":9,\"method\":\"missing\"}\n{\"broken\n")
	var output bytes.Buffer
	if err := serve(context.Background(), input, &output, service.New(context.Background())); err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(&output)
	wanted := map[uint64]string{3: "", 9: "unknown method", 0: "invalid request"}
	for range 3 {
		var reply response
		if err := decoder.Decode(&reply); err != nil {
			t.Fatal(err)
		}
		message, ok := wanted[reply.ID]
		if !ok || !strings.HasPrefix(reply.Error, message) || (message == "") != (reply.Error == "") {
			t.Fatalf("unexpected reply: %+v", reply)
		}
		delete(wanted, reply.ID)
	}
}
