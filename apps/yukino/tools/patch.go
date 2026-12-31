package tools

import (
	"bufio"
	"errors"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/bluekeyes/go-gitdiff/gitdiff"
)

type FilePatch struct {
	Type, Path, MovePath string
	diff                 *gitdiff.File
}

func ParseFilePatches(args map[string]any) ([]FilePatch, error) {
	text, _ := args["patch"].(string)
	return parsePatch(text)
}

func parsePatch(text string) ([]FilePatch, error) {
	if text == "" || !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return nil, errors.New("a UTF-8 unified diff is required")
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	if strings.HasPrefix(text, "GIT binary patch\n") || strings.Contains(text, "\nGIT binary patch\n") {
		return nil, errors.New("binary patches are not supported")
	}
	files, _, err := gitdiff.Parse(bufio.NewReaderSize(strings.NewReader(text), min(len(text), 4096)))
	if err != nil {
		return nil, err
	}
	gitHeaders := strings.Count(text, "\ndiff --git ")
	if strings.HasPrefix(text, "diff --git ") {
		gitHeaders++
	}
	if gitHeaders > 0 && gitHeaders != len(files) {
		return nil, errors.New("inconsistent Git patch headers")
	}
	if gitHeaders == 0 {
		files, err = unifiedFiles(text, files)
		if err != nil {
			return nil, err
		}
	}
	if len(files) == 0 {
		return nil, errors.New("a unified diff with file headers is required")
	}
	result := make([]FilePatch, 0, len(files))
	for _, f := range files {
		if f.IsBinary || f.IsCopy || f.IsNew && f.NewMode != 0 && f.NewMode != 0o100644 || f.OldMode != 0 && f.NewMode != 0 && f.OldMode != f.NewMode {
			return nil, errors.New("binary patches, copies and file mode changes are not supported")
		}
		p := FilePatch{Type: "update", Path: f.OldName, diff: f}
		switch {
		case f.IsNew || f.OldName == "/dev/null":
			p.Type, p.Path = "add", f.NewName
		case f.IsDelete || f.NewName == "/dev/null":
			p.Type = "delete"
		case !f.IsRename && len(f.TextFragments) == 0:
			return nil, errors.New("a patch must contain changes")
		case f.OldName != f.NewName:
			p.MovePath = f.NewName
		}
		if !validPatchPath(p.Path) || p.Type == "update" && !validPatchPath(f.NewName) {
			return nil, errors.New("invalid patch file path")
		}
		for _, h := range f.TextFragments {
			if h.OldPosition < 0 || h.NewPosition < 0 || h.OldPosition == math.MaxInt64 {
				return nil, errors.New("invalid patch line number")
			}
			// An empty range names the preceding line, while Apply uses the first affected line.
			if h.OldLines == 0 && p.Type != "add" {
				h.OldPosition++
			}
			if h.NewLines == 0 && h.NewPosition == 0 && p.Type != "delete" {
				h.NewPosition = 1
			}
		}
		result = append(result, p)
	}
	return result, nil
}

func validPatchPath(name string) bool {
	return name != "" && name != "/dev/null" && utf8.ValidString(name) && !strings.ContainsRune(name, 0)
}

// gitdiff merges traditional diff names and omits hunkless files. Recover both
// names for moves and /dev/null operations, skipping the already parsed hunks.
func unifiedFiles(text string, parsed []*gitdiff.File) ([]*gitdiff.File, error) {
	var files []*gitdiff.File
	for text != "" {
		line, rest, _ := strings.Cut(text, "\n")
		text = rest
		if line == "" || strings.HasPrefix(line, "Index: ") || strings.HasPrefix(line, "===") || strings.HasPrefix(line, "diff ") {
			continue
		}
		next, rest, _ := strings.Cut(text, "\n")
		if !strings.HasPrefix(line, "--- ") || !strings.HasPrefix(next, "+++ ") {
			return nil, errors.New("expected --- and +++ patch file headers")
		}
		text = rest
		oldName, err := unifiedPath(line[4:], "a/")
		if err != nil {
			return nil, err
		}
		newName, err := unifiedPath(next[4:], "b/")
		if err != nil {
			return nil, err
		}
		var file gitdiff.File
		if strings.HasPrefix(text, "@@ ") {
			if len(parsed) == 0 {
				return nil, errors.New("invalid patch hunk")
			}
			file.TextFragments, parsed = parsed[0].TextFragments, parsed[1:]
			for _, h := range file.TextFragments {
				_, text, _ = strings.Cut(text, "\n")
				for range h.Lines {
					_, text, _ = strings.Cut(text, "\n")
					if strings.HasPrefix(text, "\\ ") {
						_, text, _ = strings.Cut(text, "\n")
					}
				}
			}
		}
		file.OldName, file.NewName = oldName, newName
		files = append(files, &file)
	}
	if len(parsed) != 0 {
		return nil, errors.New("inconsistent patch file headers")
	}
	return files, nil
}

func unifiedPath(header, prefix string) (string, error) {
	name, _, _ := strings.Cut(header, "\t")
	if strings.HasPrefix(name, `"`) {
		var err error
		name, err = strconv.Unquote(name)
		if err != nil {
			return "", err
		}
	}
	return strings.TrimPrefix(name, prefix), nil
}

func (p FilePatch) apply(source string) (string, error) {
	crlf := strings.Contains(source, "\r\n") && strings.Count(source, "\r\n") == strings.Count(source, "\n")
	if crlf {
		source = strings.ReplaceAll(source, "\r\n", "\n")
	}
	var out strings.Builder
	out.Grow(len(source))
	if err := gitdiff.Apply(&out, strings.NewReader(source), p.diff); err != nil {
		return "", err
	}
	if crlf {
		return strings.ReplaceAll(out.String(), "\n", "\r\n"), nil
	}
	return out.String(), nil
}
