package devices

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

type Device struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	State string `json:"state"`
	Group string `json:"group"`
}

type Group struct {
	ID      string   `json:"id"`
	Devices []Device `json:"devices"`
	Error   string   `json:"error,omitempty"`
}

var uuid = regexp.MustCompile(`(?i)^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
var emulatorSerial = regexp.MustCompile(`^emulator-[0-9]{2,5}$`)
var avdName = regexp.MustCompile(`^[a-zA-Z0-9._][a-zA-Z0-9._-]{0,99}$`)

func sdkTool(subdir, name string) string {
	root := os.Getenv("ANDROID_SDK_ROOT")
	if root == "" {
		root = os.Getenv("ANDROID_HOME")
	}
	if root == "" {
		if home, err := os.UserHomeDir(); err == nil {
			switch runtime.GOOS {
			case "darwin":
				root = filepath.Join(home, "Library", "Android", "sdk")
			case "windows":
				root = filepath.Join(home, "AppData", "Local", "Android", "Sdk")
			default:
				root = filepath.Join(home, "Android", "Sdk")
			}
		}
	}
	if root != "" {
		candidate := filepath.Join(root, subdir, name)
		if runtime.GOOS == "windows" {
			candidate += ".exe"
		}
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return name
}

func cli(ctx context.Context, program string, args ...string) (string, error) {
	output, err := exec.CommandContext(ctx, program, args...).Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return "", fmt.Errorf("%s: %w: %s", filepath.Base(program), err, strings.TrimSpace(string(exit.Stderr)))
		}
		return "", fmt.Errorf("%s: %w", filepath.Base(program), err)
	}
	return strings.TrimSpace(string(output)), nil
}

func Android(ctx context.Context) (Group, error) {
	group := Group{ID: "android", Devices: []Device{}}
	emulator := sdkTool("emulator", "emulator")
	raw, err := cli(ctx, emulator, "-list-avds")
	if err != nil {
		group.Error = err.Error()
		return group, nil
	}
	names := make(map[string]string)
	adb := sdkTool("platform-tools", "adb")
	running, err := cli(ctx, adb, "devices")
	if err != nil {
		group.Error = err.Error()
	}
	for _, line := range strings.Split(running, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[1] != "device" || !emulatorSerial.MatchString(fields[0]) {
			continue
		}
		name, err := cli(ctx, adb, "-s", fields[0], "emu", "avd", "name")
		if err == nil {
			names[strings.TrimSpace(strings.SplitN(name, "\n", 2)[0])] = fields[0]
		}
	}
	for _, line := range strings.Split(raw, "\n") {
		name := strings.TrimSpace(line)
		if !avdName.MatchString(name) {
			continue
		}
		if serial, ok := names[name]; ok {
			group.Devices = append(group.Devices, Device{serial, name, "running", "Android AVD"})
		} else {
			state := "stopped"
			if group.Error != "" {
				state = "unknown"
			}
			group.Devices = append(group.Devices, Device{name, name, state, "Android AVD"})
		}
	}
	return group, nil
}

func IOS(ctx context.Context) (Group, error) {
	group := Group{ID: "ios", Devices: []Device{}}
	if runtime.GOOS != "darwin" {
		group.Error = "iOS Simulator requires macOS and Xcode."
		return group, nil
	}
	raw, err := cli(ctx, "xcrun", "simctl", "list", "devices", "available", "--json")
	if err != nil {
		group.Error = err.Error()
		return group, nil
	}
	group.Devices, err = parseSimulators(raw)
	return group, err
}

func parseSimulators(raw string) ([]Device, error) {
	var data struct {
		Devices map[string][]struct {
			UDID        string
			Name        string
			State       string
			IsAvailable bool
		}
	}
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		return nil, fmt.Errorf("decode simulators: %w", err)
	}
	list := make([]Device, 0)
	for release, devices := range data.Devices {
		if !strings.HasPrefix(release, "com.apple.CoreSimulator.SimRuntime.iOS-") {
			continue
		}
		for _, device := range devices {
			if device.IsAvailable && uuid.MatchString(device.UDID) {
				list = append(list, Device{device.UDID, device.Name, strings.ToLower(device.State), strings.TrimPrefix(release, "com.apple.CoreSimulator.SimRuntime.")})
			}
		}
	}
	return list, nil
}

func launchAndroid(ctx context.Context, id string, wipe bool) error {
	args := []string{"-avd", id}
	if wipe {
		args = append(args, "-wipe-data")
	}
	cmd := exec.Command(sdkTool("emulator", "emulator"), args...)
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func androidReconfigure(ctx context.Context, serial, name string, wipe bool) error {
	adb := sdkTool("platform-tools", "adb")
	list, err := Android(ctx)
	if err != nil {
		return err
	}
	if list.Error != "" {
		return fmt.Errorf("cannot confirm Android device state: %s", list.Error)
	}
	for _, device := range list.Devices {
		if device.Name == name && device.ID == serial {
			switch device.State {
			case "stopped":
				return launchAndroid(ctx, name, wipe)
			case "running":
				if !emulatorSerial.MatchString(serial) {
					break
				}
				if _, err := cli(ctx, adb, "-s", serial, "emu", "kill"); err != nil {
					return err
				}
				tick := time.NewTicker(350 * time.Millisecond)
				defer tick.Stop()
				for {
					select {
					case <-ctx.Done():
						return fmt.Errorf("Android emulator did not shut down in time: %w", ctx.Err())
					case <-tick.C:
						running, err := cli(ctx, adb, "devices")
						if err != nil {
							return err
						}
						attached := false
						for _, line := range strings.Split(running, "\n") {
							fields := strings.Fields(line)
							if len(fields) > 0 && fields[0] == serial {
								attached = true
								break
							}
						}
						if !attached {
							return launchAndroid(ctx, name, wipe)
						}
					}
				}
			}
		}
	}
	return fmt.Errorf("Android emulator changed since it was selected")
}

func Action(ctx context.Context, group, id, name, state, action string) error {
	switch group {
	case "android":
		switch {
		case action == "start" && avdName.MatchString(id):
			return launchAndroid(ctx, id, false)
		case action == "stop" && emulatorSerial.MatchString(id):
			_, err := cli(ctx, sdkTool("platform-tools", "adb"), "-s", id, "emu", "kill")
			return err
		case (action == "restart" || action == "reset") && avdName.MatchString(name):
			return androidReconfigure(ctx, id, name, action == "reset")
		}
	case "ios":
		if runtime.GOOS != "darwin" || !uuid.MatchString(id) {
			break
		}
		switch action {
		case "start":
			_, err := cli(ctx, "xcrun", "simctl", "boot", id)
			return err
		case "stop":
			_, err := cli(ctx, "xcrun", "simctl", "shutdown", id)
			return err
		case "restart", "reset":
			if state == "booted" {
				if _, err := cli(ctx, "xcrun", "simctl", "shutdown", id); err != nil {
					return err
				}
			}
			if action == "reset" {
				_, err := cli(ctx, "xcrun", "simctl", "erase", id)
				return err
			}
			_, err := cli(ctx, "xcrun", "simctl", "boot", id)
			return err
		}
	}
	return fmt.Errorf("unsupported device or action")
}

func LogCommand(group, id string) (func(context.Context) *exec.Cmd, error) {
	switch {
	case group == "android" && emulatorSerial.MatchString(id):
		return func(ctx context.Context) *exec.Cmd {
			return exec.CommandContext(ctx, sdkTool("platform-tools", "adb"), "-s", id, "logcat", "-T", "100")
		}, nil
	case group == "ios" && runtime.GOOS == "darwin" && uuid.MatchString(id):
		return func(ctx context.Context) *exec.Cmd {
			return exec.CommandContext(ctx, "xcrun", "simctl", "spawn", id, "log", "stream", "--style", "compact")
		}, nil
	default:
		return nil, fmt.Errorf("unsupported device log source")
	}
}
