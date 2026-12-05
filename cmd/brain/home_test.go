package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rogpeppe/go-internal/testscript"
)

// TestMain lets the test binary also run as the brain command, and gives every test in this
// package a throwaway home folder before any test runs.
//
// testscript puts a copy of the test binary named brain on PATH, and a copy started under that
// name runs main instead of the tests, so the end-to-end scripts (and the tmux sessions workers
// start) run the real binary. That copy keeps the environment its script gives it.
//
// Commands read and change the compartments under $HOME, so a test that called run() without
// setting HOME would change the real ones, which happened once. Tests that need
// their own home still set it with t.Setenv.
func TestMain(m *testing.M) {
	testscript.Main(inThrowawayHome{m}, map[string]func(){"brain": main})
}

// inThrowawayHome runs the tests with HOME, the XDG folders and the brain settings pointing away
// from the user's own.
type inThrowawayHome struct {
	m *testing.M
}

func (t inThrowawayHome) Run() int {
	home, err := os.MkdirTemp("", "brain-test-home-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "creating a throwaway home:", err)
		return 1
	}
	defer func() { _ = os.RemoveAll(home) }()
	for key, value := range map[string]string{
		"HOME":            home,
		"XDG_CACHE_HOME":  filepath.Join(home, ".cache"),
		"XDG_CONFIG_HOME": filepath.Join(home, ".config"),
		"XDG_DATA_HOME":   filepath.Join(home, ".local", "share"),
	} {
		if err := os.Setenv(key, value); err != nil {
			fmt.Fprintln(os.Stderr, "setting", key+":", err)
			return 1
		}
	}
	for _, key := range []string{"CLAUDE_CONFIG_DIR", "BRAIN_KIT_ROOT", "BRAIN_QMD", "TMUX"} {
		_ = os.Unsetenv(key)
	}
	return t.m.Run()
}

// TestTestsRunInAThrowawayHome fails if the package's tests could reach the real home folder.
func TestTestsRunInAThrowawayHome(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(home, os.TempDir()) {
		t.Fatalf("tests see HOME=%s, outside the temporary folder %s", home, os.TempDir())
	}
}
