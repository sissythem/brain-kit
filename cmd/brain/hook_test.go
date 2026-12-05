package main

import (
	"bytes"
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunHookUnknownNameFails(t *testing.T) {
	err := run(context.Background(), []string{"hook", "bell-ring"}, &bytes.Buffer{}, &bytes.Buffer{})

	assert.ErrorContains(t, err, "unknown hook 'bell-ring'")
}

func TestRunHookReportsAFailureWithoutFailingTheSession(t *testing.T) {
	t.Setenv("TMUX", "/tmp/tmux-1/default,1,0")
	t.Setenv("PATH", t.TempDir())
	var stderr bytes.Buffer

	err := run(context.Background(), []string{"hook", "bell-mark"}, &bytes.Buffer{}, &stderr)

	require.NoError(t, err)
	assert.Contains(t, stderr.String(), "brain: hook bell-mark:")
}
