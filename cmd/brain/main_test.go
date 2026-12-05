package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunVersionPrintsTheVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer

	err := run(context.Background(), []string{"version"}, &stdout, &stderr)

	require.NoError(t, err)
	assert.Equal(t, "brain dev\n", stdout.String())
	assert.Empty(t, stderr.String())
}

func TestRunVersionUsesTheBuildTimeVersion(t *testing.T) {
	t.Cleanup(func() { version = "" })
	version = "v1.2.3"
	var stdout bytes.Buffer

	err := run(context.Background(), []string{"version"}, &stdout, &bytes.Buffer{})

	require.NoError(t, err)
	assert.Equal(t, "brain v1.2.3\n", stdout.String())
}

func TestRunUnknownCommandNamesIt(t *testing.T) {
	err := run(context.Background(), []string{"frobnicate"}, &bytes.Buffer{}, &bytes.Buffer{})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "'frobnicate'")
}

func TestRunWithoutACommandOrWithAHelpWordPrintsTheCommands(t *testing.T) {
	for _, args := range [][]string{nil, {"help"}, {"-h"}, {"--help"}} {
		var stdout bytes.Buffer

		err := run(context.Background(), args, &stdout, &bytes.Buffer{})

		require.NoError(t, err)
		assert.True(t, strings.HasPrefix(stdout.String(), "Usage: brain <command>\n"), "args %v", args)
		for name := range commands {
			assert.Contains(t, stdout.String(), "\n  "+name, "help lists %s", name)
		}
	}
}
