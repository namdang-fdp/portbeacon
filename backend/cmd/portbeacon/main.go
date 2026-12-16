package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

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

func serve(ctx context.Context, input io.Reader, output io.Writer, app *service.Service) error {
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 4096), 256*1024)
	encoder := json.NewEncoder(output)
	for scanner.Scan() {
		var message request
		reply := response{}
		if err := json.Unmarshal(scanner.Bytes(), &message); err != nil || message.ID == 0 {
			reply.Error = "invalid request"
		} else {
			reply.ID = message.ID
			callCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			value, err := app.Call(callCtx, message.Method, message.Params)
			cancel()
			if err != nil {
				reply.Error = err.Error()
			} else {
				reply.Result = value
			}
		}
		if err := encoder.Encode(reply); err != nil {
			return err
		}
	}
	return scanner.Err()
}

func run() error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	app := service.New(ctx)
	defer app.Close()
	go app.Run(ctx)
	go app.SampleHost(ctx)
	return serve(ctx, os.Stdin, os.Stdout, app)
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
