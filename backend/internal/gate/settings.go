package gate

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// These functions change one entry of a settings file and leave every other byte
// as it is. Writing the file anew would change its order and layout.

type item struct {
	key        string
	start, end int // of the value
}

// inside lists what an object or array holds, and where its closing bracket is.
func inside(src []byte, start int) (items []item, closing int, err error) {
	decoder := json.NewDecoder(bytes.NewReader(src[start:]))
	open, err := decoder.Token()
	if err != nil {
		return nil, 0, err
	}
	if open != json.Delim('{') && open != json.Delim('[') {
		return nil, 0, errors.New("expected an object or a list")
	}
	for decoder.More() {
		var found item
		if open == json.Delim('{') {
			key, err := decoder.Token()
			if err != nil {
				return nil, 0, err
			}
			found.key, _ = key.(string)
		}
		var raw json.RawMessage
		if err := decoder.Decode(&raw); err != nil {
			return nil, 0, err
		}
		found.end = start + int(decoder.InputOffset())
		found.start = found.end - len(raw)
		items = append(items, found)
	}
	if _, err := decoder.Token(); err != nil {
		return nil, 0, err
	}
	return items, start + int(decoder.InputOffset()) - 1, nil
}

func child(src []byte, start int, key string, bracket byte) (int, bool, error) {
	items, _, err := inside(src, start)
	if err != nil {
		return 0, false, err
	}
	for _, i := range items {
		if i.key == key {
			if src[i.start] != bracket {
				return 0, false, fmt.Errorf("%q has an unexpected form", key)
			}
			return i.start, true, nil
		}
	}
	return 0, false, nil
}

// insert adds text as the last thing an object or array holds.
func insert(src []byte, start int, text string) ([]byte, error) {
	items, closing, err := inside(src, start)
	if err != nil {
		return nil, err
	}
	var result []byte
	if len(items) > 0 {
		at := items[len(items)-1].end
		rest := src[start+1:]
		space := rest[:len(rest)-len(bytes.TrimLeft(rest, " \t\r\n"))]
		result = append(result, src[:at]...)
		result = append(result, ',')
		result = append(result, space...)
		result = append(result, text...)
		return append(result, src[at:]...), nil
	}
	line := src[bytes.LastIndexByte(src[:start], '\n')+1:]
	indent := string(line[:len(line)-len(bytes.TrimLeft(line, " \t"))])
	result = append(result, src[:start+1]...)
	result = append(result, "\n"+indent+"  "+text+"\n"+indent...)
	return append(result, src[closing:]...), nil
}

func hookEntry(command string) string {
	quoted, _ := json.Marshal(command)
	// Marshal writes & as \u0026, which is right but hard to read.
	readable := strings.NewReplacer(`\u0026`, "&", `\u003c`, "<", `\u003e`, ">").Replace(string(quoted))
	return `{ "hooks": [{ "type": "command", "command": ` + readable + ` }] }`
}

func addHook(src []byte, command string) ([]byte, error) {
	if len(bytes.TrimSpace(src)) == 0 {
		src = []byte("{}\n")
	}
	if !json.Valid(src) {
		return nil, errors.New("it is not valid JSON")
	}
	root := bytes.IndexByte(src, '{')
	if root < 0 || len(bytes.TrimSpace(src[:root])) > 0 {
		return nil, errors.New("it does not hold an object")
	}
	hooks, found, err := child(src, root, "hooks", '{')
	if err != nil {
		return nil, err
	}
	if !found {
		return insert(src, root, `"hooks": { "SessionStart": [`+hookEntry(command)+`] }`)
	}
	list, found, err := child(src, hooks, "SessionStart", '[')
	if err != nil {
		return nil, err
	}
	if !found {
		return insert(src, hooks, `"SessionStart": [`+hookEntry(command)+`]`)
	}
	return insert(src, list, hookEntry(command))
}

// dropHook removes the hooks whose command names the stand-in program.
func dropHook(src []byte) ([]byte, error) {
	for {
		list, found, err := sessionStart(src)
		if err != nil || !found {
			return src, err
		}
		start, end, found, err := ourHook(src, list)
		if err != nil || !found {
			return src, err
		}
		src = append(append([]byte{}, src[:start]...), src[end:]...)
	}
}

func sessionStart(src []byte) (int, bool, error) {
	if !json.Valid(src) {
		return 0, false, errors.New("it is not valid JSON")
	}
	hooks, found, err := child(src, bytes.IndexByte(src, '{'), "hooks", '{')
	if err != nil || !found {
		return 0, false, err
	}
	return child(src, hooks, "SessionStart", '[')
}

// ourHook returns the bytes to cut: the whole group, or one hook of a group that
// holds others too.
func ourHook(src []byte, list int) (start, end int, found bool, err error) {
	groups, closing, err := inside(src, list)
	if err != nil {
		return 0, 0, false, err
	}
	for i, group := range groups {
		at, has, err := child(src, group.start, "hooks", '[')
		if err != nil || !has {
			continue
		}
		hooks, inner, err := inside(src, at)
		if err != nil {
			return 0, 0, false, err
		}
		for j, hook := range hooks {
			var entry struct {
				Command string `json:"command"`
			}
			if json.Unmarshal(src[hook.start:hook.end], &entry) != nil || !strings.Contains(entry.Command, marker) {
				continue
			}
			if len(hooks) > 1 {
				start, end = cut(hooks, j, at, inner)
			} else {
				start, end = cut(groups, i, list, closing)
			}
			return start, end, true, nil
		}
	}
	return 0, 0, false, nil
}

// cut takes the comma with the item: the one before it, or for the first the one
// after it.
func cut(items []item, i, opening, closing int) (int, int) {
	switch {
	case len(items) == 1:
		return opening + 1, closing
	case i == 0:
		return items[0].start, items[1].start
	}
	return items[i-1].end, items[i].end
}

const (
	marker    = "portbeacon-core' gate hook"
	shellMark = "# PortBeacon queue"
)

func addLine(src []byte, line string) []byte {
	result := append([]byte{}, src...)
	if len(src) > 0 && src[len(src)-1] != '\n' {
		result = append(result, '\n')
	}
	return append(result, line+"\n"...)
}

func dropLine(src []byte) []byte {
	var result []byte
	for line := range bytes.Lines(src) {
		if !bytes.Contains(line, []byte(shellMark)) {
			result = append(result, line...)
		}
	}
	return result
}
