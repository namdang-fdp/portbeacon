package gate

import (
	"encoding/json"
	"strings"
	"testing"
)

const ours = "[ ! -x '/x/portbeacon-core' ] || '/x/portbeacon-core' gate hook"

func TestHookIsAddedAndDroppedWithoutTouchingTheRest(t *testing.T) {
	for name, src := range map[string]string{
		"other hooks":      "{\n  \"model\": \"x\",\n  \"hooks\": {\n    \"SessionStart\": [\n      {\n        \"hooks\": [{\"type\": \"command\", \"command\": \"a && b\"}]\n      }\n    ],\n    \"Stop\": []\n  },\n  \"z\": 1.50\n}\n",
		"no SessionStart":  "{\n\t\"hooks\": {\n\t\t\"Stop\": []\n\t},\n\t\"a\": \"\\u00e9<\"\n}",
		"no hooks":         "{\"b\":1,\"a\":[1,2]}",
		"empty lists":      "{\"hooks\": {\"SessionStart\": []}}",
		"empty hooks":      "{\n  \"hooks\": {}\n}\n",
		"empty object":     "{}\n",
		"entry before one": "{\"hooks\":{\"SessionStart\":[{\"matcher\":\"startup\",\"hooks\":[{\"type\":\"command\",\"command\":\"x\"},{\"type\":\"command\",\"command\":\"y\"}]}]}}",
	} {
		added, err := addHook([]byte(src), ours)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		var settings struct {
			Hooks struct {
				SessionStart []struct {
					Hooks []struct{ Type, Command string }
				}
			}
		}
		if err := json.Unmarshal(added, &settings); err != nil {
			t.Errorf("%s: broken: %v\n%s", name, err, added)
			continue
		}
		groups := settings.Hooks.SessionStart
		if got := groups[len(groups)-1].Hooks; len(got) != 1 || got[0].Command != ours || got[0].Type != "command" {
			t.Errorf("%s: %+v", name, got)
		}
		dropped, err := dropHook(added)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		var want, got any
		_ = json.Unmarshal([]byte(src), &want)
		if err := json.Unmarshal(dropped, &got); err != nil {
			t.Errorf("%s: broken after dropping: %v\n%s", name, err, dropped)
		}
		if strings.Contains(string(dropped), marker) {
			t.Errorf("%s: the entry is still there: %s", name, dropped)
		}
		// Only lists and objects that had to be made may stay behind, empty.
		if name == "other hooks" || name == "entry before one" {
			if string(dropped) != src {
				t.Errorf("%s: other bytes changed\n%s", name, dropped)
			}
		}
	}
}

func TestHookNextToOthersInOneGroup(t *testing.T) {
	entry := `{"type":"command","command":"` + ours + `"}`
	for _, src := range []string{
		`{"hooks":{"SessionStart":[{"hooks":[` + entry + `,{"command":"x"}]}]}}`,
		`{"hooks":{"SessionStart":[{"hooks":[{"command":"x"},` + entry + `]}]}}`,
		`{"hooks":{"SessionStart":[{"hooks":[` + entry + `]},{"hooks":[{"command":"x"}]},{"hooks":[` + entry + `]}]}}`,
	} {
		got, err := dropHook([]byte(src))
		if want := `{"hooks":{"SessionStart":[{"hooks":[{"command":"x"}]}]}}`; err != nil || string(got) != want {
			t.Errorf("%s\n%v %s", src, err, got)
		}
	}
}

func TestSettingsInAnUnexpectedFormAreRefused(t *testing.T) {
	for _, src := range []string{"{", "[]", "// note\n{}", `{"hooks": []}`, `{"hooks": {"SessionStart": {}}}`, `"x"`} {
		if got, err := addHook([]byte(src), ours); err == nil {
			t.Errorf("%s: accepted: %s", src, got)
		}
	}
}
