package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// hookBinaryRoot returns a temporary folder for a test's binaries and links, and points HOME at
// it too, so nothing the test runs can reach the real home folder.
func hookBinaryRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOME", root)
	return root
}

// writeBinary writes an executable stand-in for the brain binary at path.
func writeBinary(t *testing.T, path string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755))
}

func TestHookBinaryUsesALinkOnPathToTheRunningBinary(t *testing.T) {
	root := hookBinaryRoot(t)
	running := filepath.Join(root, "Cellar", "brain-kit", "1.0.0", "bin", "brain")
	writeBinary(t, running)
	bin := filepath.Join(root, "bin")
	require.NoError(t, os.MkdirAll(bin, 0o755))
	require.NoError(t, os.Symlink(running, filepath.Join(bin, "brain")))
	t.Setenv("PATH", bin)

	got := hookBinary(running)

	assert.Equal(t, filepath.Join(bin, "brain"), got)
}

func TestHookBinaryKeepsTheLinkAfterAnUpgrade(t *testing.T) {
	root := hookBinaryRoot(t)
	oldBinary := filepath.Join(root, "Cellar", "brain-kit", "1.0.0", "bin", "brain")
	newBinary := filepath.Join(root, "Cellar", "brain-kit", "1.1.0", "bin", "brain")
	writeBinary(t, oldBinary)
	writeBinary(t, newBinary)
	bin := filepath.Join(root, "bin")
	require.NoError(t, os.MkdirAll(bin, 0o755))
	link := filepath.Join(bin, "brain")
	require.NoError(t, os.Symlink(oldBinary, link))
	t.Setenv("PATH", bin)
	written := hookBinary(oldBinary)
	// An upgrade that keeps each version in its own folder: the old version goes and the link
	// points at the new one.
	require.NoError(t, os.RemoveAll(filepath.Dir(filepath.Dir(oldBinary))))
	require.NoError(t, os.Remove(link))
	require.NoError(t, os.Symlink(newBinary, link))

	got := hookBinary(newBinary)

	assert.Equal(t, link, written)
	assert.Equal(t, written, got)
	assert.True(t, sameFile(written, newBinary), "the path written before the upgrade runs the new binary")
}

func TestHookBinaryUsesTheRunningBinaryWhenBrainOnPathIsAnotherFile(t *testing.T) {
	root := hookBinaryRoot(t)
	running := filepath.Join(root, "brain-kit", ".build", "brain")
	writeBinary(t, running)
	bin := filepath.Join(root, "bin")
	writeBinary(t, filepath.Join(bin, "brain"))
	t.Setenv("PATH", bin)

	got := hookBinary(running)

	assert.Equal(t, running, got)
}

func TestHookBinaryUsesTheRunningBinaryWhenBrainIsNotOnPath(t *testing.T) {
	root := hookBinaryRoot(t)
	running := filepath.Join(root, "brain-kit", ".build", "brain")
	writeBinary(t, running)
	t.Setenv("PATH", t.TempDir())

	got := hookBinary(running)

	assert.Equal(t, running, got)
}
