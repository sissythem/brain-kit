package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sissythem/brain-kit/internal/worker"
)

func TestParseWorkerStartArgsReadsOptionsInAnyOrder(t *testing.T) {
	opts, err := parseWorkerStartArgs([]string{"--worktree", "parser", "--dir", "/home/you/code/acme"})

	require.NoError(t, err)
	assert.Equal(t, worker.StartOptions{Slug: "parser", Dir: "/home/you/code/acme", Worktree: true}, opts)
}

func TestParseWorkerStartArgsWithoutDirUsesTheCurrentFolder(t *testing.T) {
	cwd, err := os.Getwd()
	require.NoError(t, err)

	opts, err := parseWorkerStartArgs([]string{"parser"})

	require.NoError(t, err)
	assert.Equal(t, worker.StartOptions{Slug: "parser", Dir: cwd}, opts)
}

func TestParseWorkerStartArgsRefusesBadOptions(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"unknown option", []string{"parser", "--fast"}, "unknown option for worker start: --fast"},
		{"dir without a value", []string{"parser", "--dir"}, "--dir needs a value"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseWorkerStartArgs(tt.args)

			assert.EqualError(t, err, tt.want)
		})
	}
}

func TestRunWorkerWithAnUnknownActionPrintsTheUsage(t *testing.T) {
	home := useHome(t)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude-acme"))

	err := run(context.Background(), []string{"worker", "dance"}, &bytes.Buffer{}, &bytes.Buffer{})

	assert.EqualError(t, err, workerUsage)
}

func TestRunWorkerOutsideACompartmentSaysWhy(t *testing.T) {
	home := useHome(t)
	t.Chdir(home)

	err := run(context.Background(), []string{"worker", "list"}, &bytes.Buffer{}, &bytes.Buffer{})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "no compartment active")
}

func TestRunWorkerPeekRefusesALineCountThatIsNotANumber(t *testing.T) {
	home := useHome(t)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude-acme"))

	err := run(context.Background(), []string{"worker", "peek", "parser", "many"}, &bytes.Buffer{}, &bytes.Buffer{})

	assert.EqualError(t, err, "usage: brain worker peek <slug> [lines] (lines is a number)")
}
