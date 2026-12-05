package search

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeExecutable(t *testing.T, path string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\n"), 0o700))
}

func TestFindQMDPrefersTheOverride(t *testing.T) {
	override := filepath.Join(t.TempDir(), "qmd")
	writeExecutable(t, override)
	t.Setenv("PATH", t.TempDir())

	assert.Equal(t, override, FindQMD(override, t.TempDir()))
}

func TestFindQMDLooksInTheUserInstallFolders(t *testing.T) {
	home := t.TempDir()
	local := filepath.Join(home, ".local", "bin", "qmd")
	writeExecutable(t, local)
	t.Setenv("PATH", t.TempDir())

	assert.Equal(t, local, FindQMD("", home))
}

func TestFindQMDWithoutQMDReturnsEmpty(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	assert.Empty(t, FindQMD("", t.TempDir()))
}
