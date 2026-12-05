// Package flow holds the flow rules: where a compartment's content may go, worded for its kind.
// The session-start hook prints them, so they change with brain-kit rather than with each
// profile's CLAUDE.md. The wording lives in rules/<kind>.md.
package flow

import (
	"embed"
	"fmt"
	"strings"
	"text/template"

	"github.com/sissythem/brain-kit/internal/compartment"
)

//go:embed rules/*.md
var files embed.FS

var rules = template.Must(template.ParseFS(files, "rules/*.md"))

// fileFor holds the rules file for each kind. Every kind has one, so a kind added without its
// rules fails here rather than printing nothing.
var fileFor = map[compartment.Kind]string{
	compartment.KindWork:     "work.md",
	compartment.KindProject:  "project.md",
	compartment.KindPersonal: "personal.md",
	compartment.KindUnset:    "unset.md",
}

// Rules returns the flow rules for the compartment called name, of the given kind.
func Rules(name string, kind compartment.Kind) (string, error) {
	file, ok := fileFor[kind]
	if !ok {
		return "", fmt.Errorf("no flow rules for kind %q", kind)
	}
	var out strings.Builder
	if err := rules.ExecuteTemplate(&out, file, struct{ Name string }{name}); err != nil {
		return "", err
	}
	return strings.TrimRight(out.String(), "\n"), nil
}
