package devices

import (
	"context"
	"testing"
)

func TestSimulatorListRestrictsRuntimeAndAvailability(t *testing.T) {
	list, err := parseSimulators(`{"devices":{
		"com.apple.CoreSimulator.SimRuntime.iOS-18-0":[
			{"udid":"a1111111-b222-c333-d444-555555555555","name":"iPhone","state":"Booted","isAvailable":true},
			{"udid":"a1111111-b222-c333-d444-555555555556","name":"Unavailable","isAvailable":false}
		],
		"com.apple.CoreSimulator.SimRuntime.watchOS-12-0":[
			{"udid":"a1111111-b222-c333-d444-555555555557","name":"Watch","isAvailable":true}
		]
	}}`)
	if err != nil || len(list) != 1 || list[0].Name != "iPhone" || list[0].State != "booted" {
		t.Fatalf("unexpected list: %+v, %v", list, err)
	}
}

func TestInvalidDeviceActionDoesNotRunSDK(t *testing.T) {
	if err := Action(context.Background(), "android", "-avd", "", "", "start"); err == nil {
		t.Fatal("accepted option as an emulator name")
	}
	if err := Action(context.Background(), "android", "device", "", "", "stop"); err == nil {
		t.Fatal("accepted a physical device serial")
	}
}
