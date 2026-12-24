package tools

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

type ApplyPatchTool struct{ Files *WriteFileTool }

func (*ApplyPatchTool) Name() string           { return "ApplyPatch" }
func (*ApplyPatchTool) Description() string    { return ApplyPatchDescription }
func (*ApplyPatchTool) Category() ToolCategory { return CategoryWrite }
func (t *ApplyPatchTool) Schema() map[string]any {
	return map[string]any{"name": t.Name(), "description": t.Description(), "input_schema": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"patch"}, "properties": map[string]any{"patch": map[string]any{"type": "string", "minLength": 1, "description": ApplyPatchPatchDescription}}}}
}

type patchState struct {
	path, key, content string
	info               os.FileInfo
}
type patchChange struct {
	file           FilePatch
	source, target *patchState
	content        string
}

func (s *patchState) check(cache *FileStateCache) error {
	key, err := utils.CanonicalPath(s.path, 0)
	current, statErr := os.Stat(s.path)
	if err != nil || key != s.key || statErr != nil && !os.IsNotExist(statErr) || (s.info == nil) != (current == nil) || current != nil && (!os.SameFile(s.info, current) || s.info.Size() != current.Size() || !s.info.ModTime().Equal(current.ModTime())) {
		return fmt.Errorf("patch target changed: %s", s.path)
	}
	if s.info == nil {
		if _, err := os.Lstat(s.path); !os.IsNotExist(err) {
			return fmt.Errorf("patch target changed: %s", s.path)
		}
	}
	if cache != nil && (s.info != nil || cache.Has(s.path)) {
		if ok, msg := cache.Check(s.path); !ok {
			return fmt.Errorf("%s: %s", s.path, msg)
		}
	}
	return nil
}
func (s *patchState) read(cache *FileStateCache, regular bool) error {
	entry, err := os.Lstat(s.path)
	if os.IsNotExist(err) {
		return s.check(cache)
	}
	if err != nil {
		return err
	}
	if regular && entry.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("delete and move sources cannot be symbolic links: %s", s.path)
	}
	if storage.IsPrivateStatePath(s.path) {
		if err := storage.ProtectPrivateFileSync(s.path); err != nil {
			return err
		}
	}
	s.info, err = os.Stat(s.path)
	if err != nil {
		return err
	}
	if !s.info.Mode().IsRegular() {
		return fmt.Errorf("patch targets must be regular files: %s", s.path)
	}
	if err = s.check(cache); err != nil {
		return err
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		return err
	}
	if !utf8.Valid(data) {
		return fmt.Errorf("patch requires UTF-8 text files: %s", s.path)
	}
	s.content = string(data)
	return s.check(cache)
}
func (t *ApplyPatchTool) Execute(ctx context.Context, args map[string]any) ToolResult {
	var summary, diffs, modified []string
	fail := func(err error) ToolResult {
		msg := "Error: " + err.Error()
		if ctx.Err() != nil {
			msg = OperationInterruptedError
		}
		if len(summary) > 0 {
			msg += "\nChanges already committed:\n" + strings.Join(summary, "\n")
		}
		return ToolResult{IsError: true, Output: msg, StructuredContent: fileOperations(nil, modified)}
	}
	if len(args) != 1 {
		return fail(errors.New("expected a patch argument"))
	}
	text, _ := args["patch"].(string)
	if ctx.Err() != nil {
		return fail(ctx.Err())
	}
	patch, err := parsePatch(text)
	if err != nil {
		return fail(err)
	}
	release, err := AcquireWorkspaceMutation(ctx, workingDirectory(ctx))
	if err != nil {
		return fail(err)
	}
	defer release()
	var states []*patchState
	var keys []string
	state := func(name string) (*patchState, error) {
		path := toolPath(ctx, name)
		key, err := utils.CanonicalPath(path, 0)
		if err != nil {
			return nil, err
		}
		s := &patchState{path: path, key: key}
		states = append(states, s)
		if runtime.GOOS == "windows" {
			key = strings.ToLower(key)
		}
		keys = append(keys, key)
		return s, nil
	}
	changes := make([]patchChange, len(patch))
	for i, file := range patch {
		src, err := state(file.Path)
		if err != nil {
			return fail(err)
		}
		target := src
		if file.MovePath != "" {
			target, err = state(file.MovePath)
			if err != nil {
				return fail(err)
			}
		}
		changes[i] = patchChange{file: file, source: src, target: target}
	}
	slices.Sort(keys)
	for i, key := range keys {
		if i > 0 && keys[i-1] == key {
			return fail(fmt.Errorf("multiple patch operations target the same file: %s", key))
		}
		unlock, err := fileMutations.acquire(ctx, key)
		if err != nil {
			return fail(err)
		}
		defer unlock()
	}
	check := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if blocked := checkExecutionPermission(ctx, t.Name(), args); blocked != nil {
			return errors.New(blocked.Output)
		}
		return nil
	}
	if err = check(); err != nil {
		return fail(err)
	}
	files := t.Files
	if files == nil {
		files = &WriteFileTool{}
	}
	cache := fileCacheForContext(ctx, files.FileStateCache)
	history := fileHistoryForContext(ctx, files.FileHistory)
	for i := range changes {
		c := &changes[i]
		if err = ctx.Err(); err != nil {
			return fail(err)
		}
		if err = c.source.read(cache, c.file.Type == "delete" || c.source != c.target); err != nil {
			return fail(err)
		}
		if c.file.Type == "add" && c.source.info != nil {
			return fail(fmt.Errorf("file already exists: %s", c.source.path))
		}
		if c.file.Type != "add" && c.source.info == nil {
			return fail(fmt.Errorf("file does not exist: %s", c.source.path))
		}
		if c.target != c.source {
			if err = c.target.read(cache, false); err != nil {
				return fail(err)
			}
		}
		content, err := c.file.apply(c.source.content)
		if err != nil {
			return fail(fmt.Errorf("patch does not match %s: %w", c.source.path, err))
		}
		if c.file.Type == "delete" && content != "" {
			return fail(fmt.Errorf("patch does not match %s", c.source.path))
		}
		c.content = content
	}
	for _, s := range states {
		if err = s.check(cache); err != nil {
			return fail(err)
		}
	}
	for _, c := range changes {
		src, dst := c.source, c.target
		if err = check(); err != nil {
			return fail(err)
		}
		if err = src.check(cache); err != nil {
			return fail(err)
		}
		if err = dst.check(cache); err != nil {
			return fail(err)
		}
		if c.file.Type != "delete" {
			if err = os.MkdirAll(filepath.Dir(dst.path), 0755); err != nil {
				return fail(err)
			}
		}
		if history != nil {
			history.TrackEdit(src.path)
			if dst != src {
				history.TrackEdit(dst.path)
			}
		}
		if err = check(); err != nil {
			return fail(err)
		}
		if err = src.check(cache); err != nil {
			return fail(err)
		}
		if c.file.Type != "delete" {
			if err = dst.check(cache); err != nil {
				return fail(err)
			}
			if err = storage.WriteFileAtomically(ctx, dst.path, c.content); err != nil {
				return fail(err)
			}
			if cache != nil {
				cache.Update(dst.path)
			}
			kind := "M "
			if dst.info == nil {
				kind = "A "
			}
			summary = append(summary, kind+dst.path)
			modified = append(modified, dst.path)
		}
		if c.file.Type == "delete" || src != dst {
			if err = check(); err != nil {
				return fail(err)
			}
			if err = src.check(cache); err != nil {
				return fail(err)
			}
			if err = os.Remove(src.path); err != nil {
				return fail(err)
			}
			if cache != nil {
				cache.Delete(src.path)
			}
			if src != dst {
				modified[len(modified)-1] = src.path
				modified = append(modified, dst.path)
				summary[len(summary)-1] = "M " + src.path + " → " + dst.path
			} else {
				modified = append(modified, src.path)
				summary = append(summary, "D "+src.path)
			}
		}
		if diff := BuildDiff(strings.ReplaceAll(src.content, "\r\n", "\n"), strings.ReplaceAll(c.content, "\r\n", "\n")); diff.Text != "" {
			diffs = append(diffs, dst.path+"\n"+diff.Text)
		}
	}
	msg := "Success. Updated the following files:\n" + strings.Join(summary, "\n")
	if len(diffs) > 0 {
		msg += "\n\n" + strings.Join(diffs, "\n\n")
	}
	return ToolResult{Output: msg, StructuredContent: fileOperations(nil, modified)}
}
