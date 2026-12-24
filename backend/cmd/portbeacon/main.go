package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"github.com/namdang-fdp/portbeacon/backend/internal/gate"
	"github.com/namdang-fdp/portbeacon/backend/internal/service"
)

type request struct {
	ID     uint64          `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type response struct {
	ID     uint64 `json:"id"`
	Result any    `json:"result"`
	Error  string `json:"error,omitempty"`
}

// Stopping a container gives it Docker's own ten seconds to shut down, and an
// emulator restart waits for the old one to exit.
func timeout(method string) time.Duration {
	switch method {
	case "dockerAction", "deviceAction":
		return 40 * time.Second
	}
	return 10 * time.Second
}

func serve(ctx context.Context, input io.Reader, output io.Writer, app *service.Service) error {
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 4096), 256*1024)
	encoder := json.NewEncoder(output)
	var writing sync.Mutex
	var calls sync.WaitGroup
	defer calls.Wait()
	// Closed stdin means the app has gone: end what is still running.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	send := func(reply response) error {
		writing.Lock()
		defer writing.Unlock()
		return encoder.Encode(reply)
	}
	for scanner.Scan() {
		var message request
		if err := json.Unmarshal(scanner.Bytes(), &message); err != nil || message.ID == 0 {
			if err := send(response{Error: "invalid request"}); err != nil {
				return err
			}
			continue
		}
		// Each call on its own, so a slow container stop does not hold up the
		// port list.
		calls.Go(func() {
			reply := response{ID: message.ID}
			callCtx, cancel := context.WithTimeout(ctx, timeout(message.Method))
			defer cancel()
			value, err := app.Call(callCtx, message.Method, message.Params)
			if err != nil {
				reply.Error = err.Error()
			} else {
				reply.Result = value
			}
			// A failed write means the app is gone, and so is stdin.
			_ = send(reply)
		})
	}
	return scanner.Err()
}

func run() error {
	gate.Prepare()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	app := service.New(ctx)
	defer app.Close()
	go app.Run(ctx)
	go app.SampleHost(ctx)
	return serve(ctx, os.Stdin, os.Stdout, app)
}

func main() {
	if code, handled := gate.Main(os.Args); handled {
		os.Exit(code)
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
