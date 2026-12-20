package provision

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// hookEntry is one brain-kit hook as Claude Code's settings.json holds it.
type hookEntry struct {
	event   string
	matcher string
	name    string
	timeout int
}

// brainHooks are the hooks every compartment gets, in the order they are written.
var brainHooks = []hookEntry{
	{event: "SessionStart", matcher: "startup|resume|clear|compact", name: "session-start", timeout: 15},
	{event: "SessionEnd", name: "session-end", timeout: 20},
	{event: "Notification", name: "bell-mark", timeout: 5},
	{event: "Stop", name: "bell-mark", timeout: 5},
	{event: "UserPromptSubmit", name: "bell-clear", timeout: 5},
	{event: "PreToolUse", matcher: "Bash", name: "vault-claim", timeout: 5},
	{event: "PostToolUse", matcher: claimedTools, name: "vault-claim", timeout: 5},
}

// claimedTools are the tools whose vault writes a session claims as its own: the file tools, and
// the shell, compared before and after.
const claimedTools = "Write|Edit|MultiEdit|NotebookEdit|Bash"

// ourCommand matches a hook command brain-kit wrote: the binary's `hook` subcommands, whatever
// path the binary had when the hook was written.
var ourCommand = regexp.MustCompile(`\shook (session-start|session-end|bell-mark|bell-clear|vault-claim)$`)

// InstallHooks adds brain-kit's hooks to configDir/settings.json, run by the binary at binary.
// Earlier copies of brain-kit's hooks are replaced; every other hook and setting is kept, in the
// order the file had them.
func InstallHooks(configDir, binary string) error {
	path := filepath.Join(configDir, "settings.json")
	settings, err := readObject(path)
	if err != nil {
		return err
	}
	hooks, err := settings.object("hooks")
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	for _, event := range []string{"SessionStart", "SessionEnd", "Notification", "Stop", "UserPromptSubmit", "PreToolUse", "PostToolUse"} {
		if err := replaceOurs(&hooks, event, binary); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	}
	if err := settings.set("hooks", hooks); err != nil {
		return err
	}
	return writeObject(path, settings)
}

// replaceOurs drops brain-kit's earlier entries for event and appends the current one.
func replaceOurs(hooks *object, event, binary string) error {
	var entries []json.RawMessage
	if raw, ok := hooks.get(event); ok {
		if err := json.Unmarshal(raw, &entries); err != nil {
			return fmt.Errorf("hooks.%s is not a list: %w", event, err)
		}
	}
	kept := entries[:0]
	for _, entry := range entries {
		if !isOurs(entry) {
			kept = append(kept, entry)
		}
	}
	for _, h := range brainHooks {
		if h.event == event {
			kept = append(kept, h.json(binary))
		}
	}
	return hooks.set(event, kept)
}

// isOurs reports whether a settings.json hook entry runs one of brain-kit's hooks.
func isOurs(entry json.RawMessage) bool {
	var parsed struct {
		Hooks []struct {
			Command string `json:"command"`
		} `json:"hooks"`
	}
	if json.Unmarshal(entry, &parsed) != nil {
		return false
	}
	for _, h := range parsed.Hooks {
		if ourCommand.MatchString(h.Command) {
			return true
		}
	}
	return false
}

func (h hookEntry) json(binary string) json.RawMessage {
	command := map[string]any{"type": "command", "command": fmt.Sprintf(`"%s" hook %s`, binary, h.name), "timeout": h.timeout}
	entry := map[string]any{"hooks": []any{command}}
	if h.matcher != "" {
		entry["matcher"] = h.matcher
	}
	raw, _ := json.Marshal(entry)
	return raw
}

// object is a JSON object that keeps its keys in the order it read them, so rewriting
// settings.json changes only what brain-kit owns.
type object struct {
	keys   []string
	values map[string]json.RawMessage
}

func (o *object) get(key string) (json.RawMessage, bool) {
	value, ok := o.values[key]
	return value, ok
}

func (o *object) set(key string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if o.values == nil {
		o.values = map[string]json.RawMessage{}
	}
	if _, ok := o.values[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.values[key] = raw
	return nil
}

// object returns the value at key as an object, or an empty one when the key is missing.
func (o *object) object(key string) (object, error) {
	var nested object
	raw, ok := o.get(key)
	if !ok {
		return nested, nil
	}
	if err := json.Unmarshal(raw, &nested); err != nil {
		return object{}, fmt.Errorf("%s is not an object: %w", key, err)
	}
	return nested, nil
}

// UnmarshalJSON reads a JSON object, keeping the order of its keys.
func (o *object) UnmarshalJSON(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return errors.New("not a JSON object")
	}
	o.values = map[string]json.RawMessage{}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		key, _ := token.(string)
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return err
		}
		if _, seen := o.values[key]; !seen {
			o.keys = append(o.keys, key)
		}
		o.values[key] = value
	}
	return nil
}

// MarshalJSON writes the object's keys in their original order.
func (o object) MarshalJSON() ([]byte, error) {
	var out bytes.Buffer
	out.WriteByte('{')
	for i, key := range o.keys {
		if i > 0 {
			out.WriteByte(',')
		}
		name, err := json.Marshal(key)
		if err != nil {
			return nil, err
		}
		out.Write(name)
		out.WriteByte(':')
		out.Write(o.values[key])
	}
	out.WriteByte('}')
	return out.Bytes(), nil
}

// readObject reads a JSON object from path; a missing or empty file is an empty object.
func readObject(path string) (object, error) {
	var o object
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && strings.TrimSpace(string(data)) == "") {
		return o, nil
	}
	if err != nil {
		return o, err
	}
	if err := json.Unmarshal(data, &o); err != nil {
		return o, fmt.Errorf("%s: %w", path, err)
	}
	return o, nil
}

// writeObject writes o to path, indented with two spaces as jq writes it.
func writeObject(path string, o object) error {
	compact, err := json.Marshal(o)
	if err != nil {
		return err
	}
	var indented bytes.Buffer
	if err := json.Indent(&indented, compact, "", "  "); err != nil {
		return err
	}
	indented.WriteByte('\n')
	return os.WriteFile(path, indented.Bytes(), 0o600)
}
