// Package frontmatter reads values from the frontmatter of brain-kit's markdown files: notes,
// worker briefs and skills.
package frontmatter

import (
	"bufio"
	"os"
	"strings"
)

// Value returns the value of key in a file's frontmatter (the block between a first line of `---`
// and the next `---`), or "" when the file has no frontmatter or no such key. Only `key: value`
// lines are read, which is all brain-kit writes; it is not a YAML parser.
func Value(path, key string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	// Opened only for reading, so an error from Close loses nothing.
	defer func() { _ = file.Close() }()

	scanner := bufio.NewScanner(file)
	if !scanner.Scan() || scanner.Text() != "---" {
		return "", scanner.Err()
	}
	prefix := key + ":"
	for scanner.Scan() {
		line := scanner.Text()
		if line == "---" {
			break
		}
		if value, ok := strings.CutPrefix(line, prefix); ok {
			return strings.TrimLeft(value, " \t"), nil
		}
	}
	return "", scanner.Err()
}
