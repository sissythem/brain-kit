package main

import (
	"os"
	"os/exec"
	"path/filepath"
)

// hookBinary is the path the hooks in settings.json run brain by. It is where `brain` is found on
// PATH when that is the running binary, and the running binary's own path otherwise.
//
// os.Executable gives the path with links followed on Linux. When `brain` on PATH is a link, such
// as one in ~/.local/bin or one a package manager made, that is the file the link points at now.
// An upgrade can replace that file with one somewhere else and point the link at it, so hooks that
// run the link keep working after an upgrade. A binary built in a checkout and run by its path is
// not the `brain` on PATH, so the hooks run it by that path.
func hookBinary(running string) string {
	onPath, err := exec.LookPath("brain")
	if err != nil {
		return running
	}
	onPath, err = filepath.Abs(onPath)
	if err != nil || !sameFile(onPath, running) {
		return running
	}
	return onPath
}

// sameFile reports whether a and b are the same file once links are followed. A path that cannot
// be read is not the same file as anything.
func sameFile(a, b string) bool {
	aInfo, err := os.Stat(a)
	if err != nil {
		return false
	}
	bInfo, err := os.Stat(b)
	if err != nil {
		return false
	}
	return os.SameFile(aInfo, bInfo)
}
