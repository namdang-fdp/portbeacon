package logs

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"sync"
	"time"
)

type Snapshot struct {
	Lines   []string `json:"lines"`
	Running bool     `json:"running"`
	Error   string   `json:"error,omitempty"`
}

type Stream struct {
	mu     sync.Mutex
	cancel context.CancelFunc
	timer  *time.Timer
	done   chan struct{}
	viewer Snapshot
}

func Start(ctx context.Context, command func(context.Context) *exec.Cmd) (*Stream, error) {
	childCtx, cancel := context.WithCancel(ctx)
	cmd := command(childCtx)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, err
	}
	stream := &Stream{cancel: cancel, done: make(chan struct{}), viewer: Snapshot{Lines: []string{}, Running: true}}
	stream.timer = time.AfterFunc(20*time.Second, stream.Stop)
	go func() {
		defer close(stream.done)
		defer cancel()
		err := stream.read(pipe)
		waitErr := cmd.Wait()
		stream.mu.Lock()
		defer stream.mu.Unlock()
		stream.viewer.Running = false
		if childCtx.Err() == nil {
			if err == nil {
				err = waitErr
			}
			if err != nil {
				stream.viewer.Error = err.Error()
			}
		}
		stream.timer.Stop()
	}()
	return stream, nil
}

func (s *Stream) read(pipe io.Reader) error {
	reader := bufio.NewReaderSize(pipe, 16*1024)
	for {
		chunk, more, err := reader.ReadLine()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		line := string(chunk)
		if more {
			line += "…"
			for more {
				_, more, err = reader.ReadLine()
				if err != nil && err != io.EOF {
					return err
				}
			}
		}
		s.mu.Lock()
		s.viewer.Lines = append(s.viewer.Lines, line)
		if len(s.viewer.Lines) > 150 {
			copy(s.viewer.Lines, s.viewer.Lines[1:])
			s.viewer.Lines = s.viewer.Lines[:150]
		}
		s.mu.Unlock()
	}
}

func (s *Stream) Read() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	snapshot := s.viewer
	snapshot.Lines = slices.Clone(s.viewer.Lines)
	if snapshot.Running {
		s.timer.Reset(20 * time.Second)
	}
	return snapshot
}

func (s *Stream) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.timer.Stop()
	s.cancel()
}

type Registry struct {
	mu      sync.Mutex
	current *Stream
	id      uint64
}

func (r *Registry) Replace(stream *Stream) uint64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.current != nil {
		r.current.Stop()
	}
	r.current = stream
	r.id++
	return r.id
}

func (r *Registry) Read(id uint64) (Snapshot, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.current == nil || r.id != id {
		return Snapshot{}, fmt.Errorf("log stream is no longer active")
	}
	return r.current.Read(), nil
}

func (r *Registry) Stop(id uint64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.current != nil && r.id == id {
		r.current.Stop()
		r.current = nil
	}
}

func (r *Registry) Shutdown() {
	r.mu.Lock()
	stream := r.current
	r.current = nil
	r.mu.Unlock()
	if stream != nil {
		stream.Stop()
		<-stream.done
	}
}
