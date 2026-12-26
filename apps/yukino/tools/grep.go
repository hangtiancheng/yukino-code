package tools

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"iter"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/dlclark/regexp2/v2"
	"github.com/hangtiancheng/yukino-code/apps/yukino/internal/parallel"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
)

type GrepTraversalLimits struct{ MaxEntries, MaxDepth int }
type GrepTool struct{ TraversalLimits *GrepTraversalLimits }

func (t *GrepTool) Name() string           { return "Grep" }
func (t *GrepTool) Description() string    { return GrepDescription }
func (t *GrepTool) Category() ToolCategory { return CategoryRead }
func (t *GrepTool) Schema() map[string]any {
	return map[string]any{"name": t.Name(), "description": t.Description(), "input_schema": map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{
		"pattern": map[string]any{"type": "string", "description": "Case-insensitive regular expression matched against each line. Escape backslashes in JSON; use ReadFile for surrounding context."},
		"path":    map[string]any{"type": "string", "description": "Directory or file, absolute or relative to the Agent's working directory (default '.'). Narrow the path to reduce output.", "default": "."},
		"include": map[string]any{"type": "string", "description": "Optional filename glob. Bare patterns such as '*.ts' match at any depth; patterns with '/' match paths relative to the Agent's working directory."},
	}, "required": []string{"pattern"}}}
}

const grepPatternTimeoutError = "Error: the pattern timed out while matching (likely catastrophic backtracking). Simplify it — avoid nested quantifiers such as (a+)+ — or narrow the path/include filter."
const unicodeWord = `\p{L}\p{M}\p{N}_`

var unicodeGrepEscapes = regexp.MustCompile(`\\(?:[bBwWdDsS]|[pP]\{(?:Script|sc)=)`)
var bracedHex = regexp.MustCompile(`^\{([0-9a-fA-F]{1,6})\}`)

var grepPatternTokens = regexp.MustCompile(`(?s)\\(?:[pP]\{[^}]*\}|[xuU]\{[[:xdigit:]]+\}|x[[:xdigit:]]{2}|u[[:xdigit:]]{4}|U[[:xdigit:]]{8}|.)|[\[\]{\n\x00]`)
var grepRepetition = regexp.MustCompile(`^\{\s*\d+\s*(?:,\s*\d*\s*)?\}`)

// RE2 accepts malformed counted repetitions as literals. Check the line-based
// ripgrep restrictions before either matcher runs, even for an empty search.
func validateGrepPattern(pattern string) error {
	inClass := false
	for _, span := range grepPatternTokens.FindAllStringIndex(pattern, -1) {
		start, end := span[0], span[1]
		token := pattern[start:end]
		switch token {
		case "[":
			inClass = true
			continue
		case "]":
			inClass = false
			continue
		}
		if inClass && !(start > 0 && pattern[start-1] == '[' && end < len(pattern) && pattern[end] == ']') {
			continue
		}
		if token == "{" && !inClass && (start == 0 || !grepRepetition.MatchString(pattern[start:])) {
			return fmt.Errorf("invalid counted repetition")
		}
		if len(token) > 2 && strings.ContainsAny(token[1:2], "xuU") {
			if code, err := strconv.ParseUint(strings.Trim(token[2:], "{}"), 16, 32); err == nil && code <= utf8.MaxRune {
				token = string(rune(code))
			}
		}
		switch token {
		case `\n`, "\n":
			return fmt.Errorf("newline matching requires multiline mode")
		case "\x00":
			return fmt.Errorf("matching a NUL byte is impossible with binary detection")
		}
	}
	return nil
}

func unicodeGrepPattern(pattern string) string {
	var out strings.Builder
	inClass := false
	for i := 0; i < len(pattern); i++ {
		ch := pattern[i]
		if ch == '\\' && i+1 < len(pattern) {
			next := pattern[i+1]
			if next == 'x' {
				if hex := bracedHex.FindStringSubmatch(pattern[i+2:]); hex != nil {
					value, _ := strconv.ParseInt(hex[1], 16, 32)
					if value <= 0x10ffff {
						out.WriteString(`\u` + hex[0])
						i += 1 + len(hex[0])
						continue
					}
				}
			}
			replacements := map[byte]string{'w': "[" + unicodeWord + "]", 'W': "[^" + unicodeWord + "]", 'd': `\p{Nd}`, 'D': `\P{Nd}`,
				'b': "(?:(?<![" + unicodeWord + "])(?=[" + unicodeWord + "])|(?<=[" + unicodeWord + "])(?![" + unicodeWord + "]))",
				'B': "(?:(?<=[" + unicodeWord + "])(?=[" + unicodeWord + "])|(?<![" + unicodeWord + "])(?![" + unicodeWord + "]))"}
			if inClass {
				replacements = map[byte]string{'w': unicodeWord, 'd': `\p{Nd}`}
			}
			if replacement, ok := replacements[next]; ok {
				out.WriteString(replacement)
			} else {
				out.WriteByte(ch)
				out.WriteByte(next)
			}
			i++
			continue
		}
		if ch == '[' && !inClass {
			inClass = true
		} else if ch == ']' && inClass {
			inClass = false
		}
		out.WriteByte(ch)
	}
	return out.String()
}

func (t *GrepTool) Execute(ctx context.Context, args map[string]any) ToolResult {
	if ctx.Err() != nil {
		return ToolResult{Output: OperationInterruptedError, IsError: true}
	}
	pattern, _ := args["pattern"].(string)
	if pattern == "" {
		return ToolResult{Output: "Error: pattern is required", IsError: true}
	}
	if err := validateGrepPattern(pattern); err != nil {
		return ToolResult{Output: "Error: regex parse error: " + err.Error(), IsError: true}
	}
	// Share the linear-time matcher across workers. Unicode word boundaries
	// and character classes need regexp2's Unicode semantics.
	var linear *regexp.Regexp
	var unicodeRE *regexp2.Regexp
	var unicodeSource string
	const flags = regexp2.ECMAScript | regexp2.Unicode | regexp2.IgnoreCase
	var err error
	if !unicodeGrepEscapes.MatchString(pattern) {
		linear, err = regexp.Compile("(?i)" + pattern)
	} else {
		unicodeSource = unicodeGrepPattern(pattern)
		unicodeRE, err = regexp2.Compile(unicodeSource, flags)
	}
	if err != nil {
		return ToolResult{Output: "Error: regex parse error: " + err.Error(), IsError: true}
	}
	var required []byte
	if regexp.QuoteMeta(pattern) == pattern {
		// Use only letters whose case equivalents are ASCII. The matcher verifies every candidate.
		for _, r := range strings.ToLower(pattern) {
			if r >= 'a' && r <= 'z' && r != 'i' && r != 'k' && r != 's' && !bytes.ContainsRune(required, r) {
				required = append(required, byte(r))
				if len(required) == 4 {
					break
				}
			}
		}
	}
	workers := sync.Pool{New: func() any {
		worker := &grepWorker{required: required, linear: linear}
		if unicodeRE != nil {
			worker.re = regexp2.MustCompile(unicodeSource, flags)
		}
		return worker
	}}
	if unicodeRE != nil {
		workers.Put(&grepWorker{required: required, re: unicodeRE})
	}
	searchPath, _ := args["path"].(string)
	if searchPath == "" {
		searchPath = "."
	}
	searchPath = toolPath(ctx, searchPath)
	include, _ := args["include"].(string)
	limits := GrepTraversalLimits{MaxTraversedEntries, MaxTraversalDepth}
	if t.TraversalLimits != nil {
		limits = *t.TraversalLimits
	}
	execution, _ := ctx.Value(executionContextKey{}).(ExecutionContext)
	results := searchOutput{max: MaxSearchResults}
	shortened, large, visited := 0, 0, 0
	entryLimit, depthLimit := false, false
	var searchErr error
	cwd := workingDirectory(ctx)
	matcher := newGlobMatcher(include)
	const batchFiles = 32
	const batchBytes = 8 << 20
	var batch []grepFile
	var size int64
	commit := func(file *grepFile) {
		if file.err != nil {
			searchErr = file.err
			return
		}
		if file.large {
			large++
			return
		}
		for i, line := range file.output.lines {
			if !results.append(line) {
				return
			}
			if file.shortened[i] {
				shortened++
			}
		}
		if file.output.limit != "" {
			results.limit = file.output.limit
			if len(results.lines) == results.max {
				results.limit = "matches"
			}
		}
	}
	flush := func() {
		if len(batch) == 0 {
			return
		}
		scanCtx, cancel := context.WithCancel(ctx)
		defer cancel()
		var mu sync.Mutex
		var ready [batchFiles]bool
		next := 0
		parallel.For(len(batch), func(i int) {
			mu.Lock()
			if scanCtx.Err() != nil {
				mu.Unlock()
				return
			}
			output := &batch[i].output
			output.max = results.max - len(results.lines)
			output.bytes = results.bytes
			if len(results.lines) > 0 {
				output.bytes++ // Separator before the first new match.
			}
			mu.Unlock()

			worker := workers.Get().(*grepWorker)
			defer workers.Put(worker)
			worker.scan(scanCtx, &batch[i])

			// Only the contiguous prefix can determine truncation in traversal order.
			mu.Lock()
			defer mu.Unlock()
			ready[i] = true
			for next < len(batch) && ready[next] && scanCtx.Err() == nil {
				commit(&batch[next])
				next++
				if searchErr != nil || results.limit != "" {
					cancel()
				}
			}
		})
		clear(batch)
		batch = batch[:0]
		size = 0
	}
	enqueue := func(path string, info os.FileInfo, root bool) {
		relative, _ := filepath.Rel(cwd, path)
		if !root && include != "" && !matcher.matches(filepath.ToSlash(relative)) {
			return
		}
		if !searchAllowed(execution, path, false) {
			return
		}
		if size+info.Size() > batchBytes {
			flush()
		}
		if searchErr != nil || results.limit != "" {
			return
		}
		batch = append(batch, grepFile{path: path, relative: relative, size: info.Size()})
		size += info.Size()
		if len(batch) >= batchFiles || size >= batchBytes {
			flush()
		}
	}
	var walk func(string, int)
	walk = func(dir string, depth int) {
		if searchErr != nil || results.limit != "" || entryLimit {
			return
		}
		entries, err := os.Open(dir)
		if err != nil {
			return
		}
		defer entries.Close()
		for {
			batch, err := entries.ReadDir(64)
			if len(batch) == 0 {
				return
			}
			for _, entry := range batch {
				if ctx.Err() != nil {
					searchErr = ctx.Err()
					return
				}
				if searchErr != nil || results.limit != "" || entryLimit {
					return
				}
				if visited >= limits.MaxEntries {
					entryLimit = true
					return
				}
				visited++
				if SkipDirs[entry.Name()] {
					continue
				}
				path := filepath.Join(dir, entry.Name())
				info, e := entry.Info()
				if e != nil {
					continue
				}
				if info.Mode()&os.ModeSymlink != 0 {
					info, e = os.Stat(path)
					if e != nil || !info.Mode().IsRegular() {
						continue
					}
				}
				if info.IsDir() {
					if !searchAllowed(execution, path, true) {
						continue
					}
					if depth >= limits.MaxDepth {
						depthLimit = true
						continue
					}
					walk(path, depth+1)
				} else if info.Mode().IsRegular() {
					enqueue(path, info, false)
				}
			}
			if err != nil {
				return
			}
		}
	}
	info, err := os.Stat(searchPath)
	if err != nil {
		searchErr = err
	} else if info.Mode().IsRegular() {
		enqueue(searchPath, info, true)
	} else if info.IsDir() {
		walk(searchPath, 0)
	}
	if ctx.Err() == nil && searchErr == nil && results.limit == "" {
		flush()
	}
	if ctx.Err() != nil {
		return ToolResult{Output: OperationInterruptedError, IsError: true}
	}
	if searchErr != nil {
		output := searchErr.Error()
		if output != grepPatternTimeoutError {
			output = "Error: " + output
		}
		return ToolResult{Output: output, IsError: true}
	}
	var notices []string
	if results.limit == "matches" {
		notices = append(notices, "results truncated at 500 matches")
	}
	if results.limit == "bytes" {
		notices = append(notices, "results truncated at 50KB; narrow the path, pattern or include filter")
	}
	if shortened > 0 {
		notices = append(notices, fmt.Sprintf("%d long matching line(s) shortened to 2000 bytes; use ReadFile for full lines", shortened))
	}
	if entryLimit {
		notices = append(notices, fmt.Sprintf("search truncated after visiting %d entries", limits.MaxEntries))
	}
	if depthLimit {
		notices = append(notices, fmt.Sprintf("search truncated: directories deeper than %d levels were skipped", limits.MaxDepth))
	}
	if large > 0 {
		notices = append(notices, fmt.Sprintf("%d file(s) over 25MB were skipped", large))
	}
	output := strings.Join(results.lines, "\n")
	if output == "" {
		output = "No matches found."
	}
	if len(notices) > 0 {
		output += "\n\n(" + strings.Join(notices, ")\n(") + ")"
	}
	return ToolResult{Output: output}
}

type grepFile struct {
	path, relative string
	size           int64
	output         searchOutput
	shortened      map[int]bool
	large          bool
	err            error
}

type grepWorker struct {
	required []byte
	linear   *regexp.Regexp
	re       *regexp2.Regexp
	buf      []byte
}

func (w *grepWorker) candidates(ctx context.Context, data []byte) iter.Seq2[int, string] {
	return func(yield func(int, string) bool) {
		number := 0
		if len(w.required) == 0 {
			for line := range strings.Lines(string(data)) {
				number++
				if ctx.Err() != nil || !yield(number, strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")) {
					return
				}
			}
			return
		}
	lines:
		for raw := range bytes.Lines(data) {
			number++
			if ctx.Err() != nil {
				return
			}
			for _, letter := range w.required {
				if bytes.IndexByte(raw, letter) < 0 && bytes.IndexByte(raw, letter-32) < 0 {
					continue lines
				}
			}
			if !yield(number, string(bytes.TrimSuffix(bytes.TrimSuffix(raw, []byte("\n")), []byte("\r")))) {
				return
			}
		}
	}
}

func (w *grepWorker) scan(ctx context.Context, file *grepFile) {
	if file.size > MaxGrepFileBytes {
		file.large = true
		return
	}
	var f *os.File
	var err error
	if storage.IsPrivateStatePath(file.path) {
		f, err = storage.OpenPrivateFile(file.path, os.O_RDONLY)
	} else {
		f, err = os.Open(file.path)
	}
	if err != nil {
		return
	}
	defer f.Close()
	need := file.size + 1
	data := w.buf
	if int64(cap(data)) < need {
		data = make([]byte, need)
		if need <= 1<<20 {
			w.buf = data
		}
	}
	data = data[:need]
	n, err := io.ReadFull(f, data)
	if err == nil {
		extra, readErr := io.ReadAll(io.LimitReader(f, MaxGrepFileBytes+1-need))
		if readErr != nil {
			return
		}
		data = append(data, extra...)
	} else if err == io.EOF || err == io.ErrUnexpectedEOF {
		data = data[:n]
	} else {
		return
	}
	if len(data) > MaxGrepFileBytes {
		file.large = true
		return
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return
	}
	if !utf8.Valid(data) {
		data = bytes.ToValidUTF8(data, []byte("�"))
	}
	var deadline time.Time
	if w.re != nil {
		deadline = time.Now().Add(min(10*time.Second, max(2*time.Second, time.Duration((file.size+1023)/1024)*5*time.Millisecond)))
	}
	for number, line := range w.candidates(ctx, data) {
		if w.linear != nil {
			if !w.linear.MatchString(line) {
				continue
			}
		} else {
			w.re.MatchTimeout = time.Until(deadline)
			if w.re.MatchTimeout <= 0 {
				file.err = fmt.Errorf("%s", grepPatternTimeoutError)
				return
			}
			matched, err := w.re.MatchString(line)
			if err != nil {
				file.err = fmt.Errorf("%s", grepPatternTimeoutError)
				return
			}
			if !matched {
				continue
			}
		}
		preview := takeUTF8Prefix(line, MaxMatchLineBytes)
		if len(preview) < len(line) {
			if file.shortened == nil {
				file.shortened = make(map[int]bool)
			}
			file.shortened[len(file.output.lines)] = true
			preview += "…"
		}
		if !file.output.append(fmt.Sprintf("%s:%d:%s", file.relative, number, preview)) {
			return
		}
	}
}
