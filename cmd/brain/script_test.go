package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rogpeppe/go-internal/testscript"
)

// TestScripts runs the end-to-end cases in testdata/script, one throwaway home each.
func TestScripts(t *testing.T) {
	stubs, err := filepath.Abs(filepath.Join("testdata", "stubs"))
	if err != nil {
		t.Fatal(err)
	}
	testscript.Run(t, testscript.Params{
		Dir:                 filepath.Join("testdata", "script"),
		Setup:               func(env *testscript.Env) error { return setupScriptEnv(env, stubs) },
		RequireExplicitExec: true,
		Cmds: map[string]func(ts *testscript.TestScript, neg bool, args []string){
			"envsubst":   cmdEnvsubst,
			"hookgroups": cmdHookGroups,
			"waitfor":    cmdWaitFor,
		},
	})
}

// setupScriptEnv gives each script an environment of its own: a
// home folder of its own, so brain never reads or changes the user's compartments, git that
// ignores the user's configuration, the stand-ins for claude and gh first on PATH, and a private
// tmux server, killed when the script ends, so a script never sees
// or touches the user's sessions.
func setupScriptEnv(env *testscript.Env, stubs string) error {
	home := filepath.Join(env.WorkDir, "home")
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}
	// The socket folder is kept short because a socket path is limited to about a hundred bytes
	// on macOS, and $WORK is already long there.
	socketDir, err := os.MkdirTemp("", "bks")
	if err != nil {
		return err
	}
	env.Defer(func() {
		kill := exec.Command("tmux", "kill-server")
		kill.Env = append(os.Environ(), "TMUX_TMPDIR="+socketDir)
		_ = kill.Run()
		_ = os.RemoveAll(socketDir)
	})
	lumoPath, err := pathWithoutClaude(env, stubs)
	if err != nil {
		return err
	}
	vars := map[string]string{
		"LUMO_PATH":         lumoPath,
		"HOME":              home,
		"XDG_CACHE_HOME":    filepath.Join(home, ".cache"),
		"XDG_CONFIG_HOME":   filepath.Join(home, ".config"),
		"XDG_DATA_HOME":     filepath.Join(home, ".local", "share"),
		"CLAUDE_CONFIG_DIR": "",
		"BRAIN_QMD":         "",
		"PATH":              stubs + string(filepath.ListSeparator) + env.Getenv("PATH"),
		"TMUX_TMPDIR":       socketDir,
		// testscript passes no locale through, and without a UTF-8 one tmux replaces the bell in
		// a session name with underscores.
		"LANG":                "C.UTF-8",
		"GIT_CONFIG_GLOBAL":   os.DevNull,
		"GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME":     "t",
		"GIT_AUTHOR_EMAIL":    "t@example.org",
		"GIT_COMMITTER_NAME":  "t",
		"GIT_COMMITTER_EMAIL": "t@example.org",
	}
	for key, value := range vars {
		env.Setenv(key, value)
	}
	return nil
}

// pathWithoutClaude is a PATH with the stand-in for lumo and no folder that holds a claude.
func pathWithoutClaude(env *testscript.Env, stubs string) (string, error) {
	kept := []string{filepath.Join(filepath.Dir(stubs), "lumo-stubs")}
	for _, dir := range filepath.SplitList(env.Getenv("PATH")) {
		if _, err := os.Stat(filepath.Join(dir, "claude")); os.IsNotExist(err) {
			kept = append(kept, dir)
		}
	}
	return strings.Join(kept, string(filepath.ListSeparator)), nil
}

// cmdEnvsubst replaces $VAR and ${VAR} in each named file with the script's environment, for
// files whose content needs paths under $HOME, such as a hook's JSON input or a brain.toml.
//
//	envsubst file...
func cmdEnvsubst(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) == 0 {
		ts.Fatalf("usage: envsubst file...")
	}
	for _, name := range args {
		path := ts.MkAbs(name)
		content := ts.ReadFile(name)
		ts.Check(os.WriteFile(path, []byte(os.Expand(content, ts.Getenv)), 0o600))
	}
}

// cmdHookGroups checks how many hook groups a settings.json has for one event, so a script can
// check that `brain new` and `brain guard` neither duplicate their own hooks nor drop anyone
// else's.
//
//	hookgroups settings.json event n
func cmdHookGroups(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) != 3 {
		ts.Fatalf("usage: hookgroups settings.json event n")
	}
	want, err := strconv.Atoi(args[2])
	ts.Check(err)
	var settings struct {
		Hooks map[string][]json.RawMessage `json:"hooks"`
	}
	ts.Check(json.Unmarshal([]byte(ts.ReadFile(args[0])), &settings))
	if got := len(settings.Hooks[args[1]]); got != want {
		ts.Fatalf("%s has %d %s hook groups, want %d", args[0], got, args[1], want)
	}
}

// cmdWaitFor waits up to ten seconds for a file to exist and match a regular expression. Worker
// sessions start Claude in tmux, in the background, so a script waits for the stand-in to record
// its call rather than sleeping for a fixed time.
//
//	waitfor file pattern
func cmdWaitFor(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) != 2 {
		ts.Fatalf("usage: waitfor file pattern")
	}
	pattern, err := regexp.Compile(args[1])
	ts.Check(err)
	path := ts.MkAbs(args[0])
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if content, err := os.ReadFile(path); err == nil && pattern.Match(content) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	ts.Fatalf("%s did not match %q within ten seconds", args[0], args[1])
}
