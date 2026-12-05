// Package brainkit holds the files brain-kit installs: the skills it links into each compartment
// and the template every new vault starts from. They live at the repository root, where people
// edit them, and go:embed only reaches files in or below its package's folder, so they are
// embedded here rather than in internal/.
package brainkit

import "embed"

// Assets holds skills/ and templates/. The all: prefix keeps the .gitkeep files that give a new
// vault its empty folders.
//
//go:embed all:skills all:templates
var Assets embed.FS
