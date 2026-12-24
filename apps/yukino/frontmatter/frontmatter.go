// Package frontmatter extracts a leading YAML frontmatter block.
package frontmatter

import (
	"regexp"
	"strings"
)

var opening = regexp.MustCompile(`^---[ \t]*\r?\n`)
var closing = regexp.MustCompile(`(?m)^---[ \t]*(?:\r?\n|\z)`)

// Split preserves YAML whitespace because block scalars depend on line endings.
func Split(content string) (frontmatter, body string, ok bool) {
	content = strings.TrimPrefix(content, "\ufeff")
	if start := opening.FindStringIndex(content); start != nil {
		rest := content[start[1]:]
		if end := closing.FindStringIndex(rest); end != nil {
			return rest[:end[0]], strings.TrimSpace(rest[end[1]:]), true
		}
	}
	return "", strings.TrimSpace(content), false
}
