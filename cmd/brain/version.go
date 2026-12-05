package main

import (
	"context"
	"fmt"
	"io"
	"runtime/debug"
)

// version is set when building a release: go build -ldflags "-X main.version=v1.2.3".
var version = ""

func runVersion(_ context.Context, _ []string, stdout, _ io.Writer) error {
	_, err := fmt.Fprintf(stdout, "brain %s\n", buildVersion())
	return err
}

// buildVersion is the version set at build time, else the one Go records in the binary (the
// module version for `go install`, a pseudo-version from the git commit for a local build), else
// "dev" when there is neither, as in tests.
func buildVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}
