package worker

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"strings"
)

// assignment is the one line form of a worker record: KEY="value". The value has no escaping, so
// it may not hold a quote, a dollar sign, a backtick or a backslash; a line with one is refused
// rather than guessed at.
var assignment = regexp.MustCompile(`^([A-Z][A-Z0-9_]*)="([^"$` + "`" + `\\]*)"$`)

// readAssignments reads a file of KEY="value" lines. Blank lines and lines starting with # are
// skipped; any other line is an error naming its line number. A key set twice keeps its last
// value.
func readAssignments(path string) (map[string]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	// Opened only for reading, so an error from Close loses nothing.
	defer func() { _ = file.Close() }()

	values := map[string]string{}
	scanner := bufio.NewScanner(file)
	for lineNumber := 1; scanner.Scan(); lineNumber++ {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		match := assignment.FindStringSubmatch(line)
		if match == nil {
			return nil, fmt.Errorf("%s line %d: not a KEY=\"value\" setting", path, lineNumber)
		}
		values[match[1]] = match[2]
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	return values, nil
}
