package tools

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/sergi/go-diff/diffmatchpatch"
)

const (
	diffContextLines = 3
	maxDiffLines     = 200
)

type DiffResult struct {
	Omitted   bool
	Text      string
	Additions int
	Removals  int
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func BuildDiff(oldContent, newContent string) DiffResult {
	if oldContent == newContent {
		return DiffResult{}
	}
	omitted := DiffResult{Omitted: true, Text: "Diff omitted: calculation budget exceeded; line counts unavailable."}
	// Each unique line needs one Unicode scalar in DiffLinesToRunes.
	if strings.Count(oldContent, "\n")+strings.Count(newContent, "\n") > 1_100_000 {
		return omitted
	}
	started := time.Now()
	engine := diffmatchpatch.New()
	engine.DiffTimeout = time.Second
	before, after, _ := engine.DiffLinesToRunes(oldContent, newContent)
	edits := engine.DiffMainRunes(before, after, false)
	if time.Since(started) >= engine.DiffTimeout {
		return omitted
	}
	var result DiffResult
	var output []string
	oldLine, newLine := 1, 1
	for i, edit := range edits {
		n := utf8.RuneCountInString(edit.Text)
		first, last := 0, n
		prefix := " "
		line := newLine
		content := newContent
		switch edit.Type {
		case diffmatchpatch.DiffDelete:
			prefix = "-"
			line = oldLine
			content = oldContent
			result.Removals += n
		case diffmatchpatch.DiffInsert:
			prefix = "+"
			result.Additions += n
		case diffmatchpatch.DiffEqual:
			if i == 0 {
				first = max(0, n-diffContextLines)
			}
			if i == len(edits)-1 {
				last = min(n, diffContextLines)
			}
		}
		for j := 0; j < n; j++ {
			var value string
			value, content, _ = strings.Cut(content, "\n")
			if len(output) > maxDiffLines || j < first || j >= last {
				continue
			}
			if edit.Type == diffmatchpatch.DiffEqual && i > 0 && i < len(edits)-1 && j >= diffContextLines && j < n-diffContextLines {
				if j == diffContextLines {
					output = append(output, "  ...")
				}
				continue
			}
			output = append(output, fmt.Sprintf("%s %4d  %s", prefix, line+j, value))
		}
		if edit.Type != diffmatchpatch.DiffInsert {
			oldLine += n
			if edit.Type == diffmatchpatch.DiffEqual {
				oldContent = oldContent[len(newContent)-len(content):]
			} else {
				oldContent = content
			}
		}
		if edit.Type != diffmatchpatch.DiffDelete {
			newLine += n
			newContent = content
		}
	}
	if len(output) > maxDiffLines {
		output[maxDiffLines] = fmt.Sprintf("  ... (diff truncated at %d lines)", maxDiffLines)
	}
	result.Text = strings.Join(output, "\n")
	return result
}
