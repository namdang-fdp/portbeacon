//go:build !linux

package gate

import "errors"

const Supported = false

var errUnsupported = errors.New("the queue for heavy commands works on Linux only")

type State struct {
	On   bool  `json:"on"`
	Jobs []Job `json:"jobs"`
}

func Main([]string) (int, bool) { return 0, false }
func Prepare()                  {}
func Read() (State, error)      { return State{}, errUnsupported }
func Switch(bool) error         { return errUnsupported }
func Change(Changes) error      { return errUnsupported }
func Act(int, string) error     { return errUnsupported }
