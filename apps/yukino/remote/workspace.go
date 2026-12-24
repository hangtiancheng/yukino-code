package remote

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path"
	"strings"
	"unicode/utf8"
)

const (
	workspaceLimit       = 512 * 1024
	workspaceInvalid     = "Choose a regular file or folder inside the workspace."
	workspaceTextOnly    = "Only UTF-8 text files up to 512 KiB can be edited."
	workspaceConflict    = "The file changed on disk. Reload it or save a copy."
	workspaceUnavailable = "Cannot access this path. Refresh and check file permissions."
)

type workspaceRequest struct {
	RequestID string `json:"requestId"`
	Op        string `json:"op"`
	Path      string `json:"path"`
	Content   string `json:"content"`
	Version   string `json:"version"`
}

type workspaceResult map[string]any

func workspaceError(message string) workspaceResult {
	return workspaceResult{"op": "error", "message": message}
}

func (s *Server) workspaceRoot() string {
	s.snapshotMu.RLock()
	defer s.snapshotMu.RUnlock()
	if s.ag != nil {
		return s.ag.CurrentCwd()
	}
	if s.projectCwd != "" {
		return s.projectCwd
	}
	return mustGetwd()
}

func (s *Server) workspace(req workspaceRequest) workspaceResult {
	root := s.workspaceRoot()
	if req.Op == "save" {
		s.workspaceMu.Lock()
		defer s.workspaceMu.Unlock()
	}
	result := req.run(root)
	if result["op"] == "save" {
		s.fileCacheMu.Lock()
		s.fileCacheKey = ""
		s.fileCacheMu.Unlock()
	}
	return result
}

func workspaceName(name string) bool {
	return name != "" && name != "." && name != ".." && utf8.ValidString(name) && !strings.ContainsAny(name, "\\/:\x00")
}

func versionOf(data []byte) string {
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

func (req workspaceRequest) run(cwd string) workspaceResult {
	root, err := os.OpenRoot(cwd)
	if err != nil {
		return workspaceError(workspaceUnavailable)
	}
	defer root.Close()
	name := req.Path
	if name == "" && req.Op == "list" {
		name = "."
	} else {
		prefix := "."
		for _, part := range strings.Split(name, "/") {
			if !workspaceName(part) {
				return workspaceError(workspaceInvalid)
			}
			prefix = path.Join(prefix, part)
			if prefix == name && req.Op == "save" && req.Version == "" {
				break
			}
			stat, err := root.Lstat(prefix)
			if err != nil {
				return workspaceError(workspaceUnavailable)
			}
			if prefix != name || req.Op == "list" {
				if !stat.IsDir() {
					return workspaceError(workspaceInvalid)
				}
			} else if !stat.Mode().IsRegular() {
				return workspaceError(workspaceInvalid)
			}
		}
	}
	if req.Op == "save" {
		if len(req.Content) > workspaceLimit || strings.ContainsRune(req.Content, 0) || !utf8.ValidString(req.Content) {
			return workspaceError(workspaceTextOnly)
		}
		if req.Version == "" {
			return req.save(root, 0600)
		}
	}
	file, err := root.Open(name)
	if err != nil {
		return workspaceError(workspaceUnavailable)
	}
	defer file.Close()
	if req.Op == "list" {
		entries := []map[string]any{}
		for {
			batch, err := file.ReadDir(128)
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return workspaceError(workspaceUnavailable)
			}
			for _, entry := range batch {
				if (!entry.IsDir() && !entry.Type().IsRegular()) || !workspaceName(entry.Name()) {
					continue
				}
				entries = append(entries, map[string]any{"name": entry.Name(), "directory": entry.IsDir()})
				if len(entries) > 5000 {
					return workspaceError("This folder has more than 5,000 entries.")
				}
			}
		}
		return workspaceResult{"op": "list", "entries": entries}
	}
	stat, err := file.Stat()
	if err != nil || !stat.Mode().IsRegular() {
		return workspaceError(workspaceInvalid)
	}
	data, err := io.ReadAll(io.LimitReader(file, workspaceLimit+1))
	if err != nil {
		return workspaceError(workspaceUnavailable)
	}
	if len(data) > workspaceLimit || bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		return workspaceError(workspaceTextOnly)
	}
	version := versionOf(data)
	if req.Op == "read" {
		return workspaceResult{"op": "read", "content": string(data), "version": version}
	}
	if version != req.Version {
		return workspaceError(workspaceConflict)
	}
	return req.save(root, stat.Mode().Perm())
}

func (req workspaceRequest) save(root *os.Root, mode os.FileMode) workspaceResult {
	name := req.Path
	if req.Version != "" {
		name = path.Join(path.Dir(name), ".yukino-"+rand.Text())
	}
	file, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		return workspaceError(workspaceConflict)
	}
	if err != nil {
		return workspaceError(workspaceUnavailable)
	}
	_, err = file.WriteString(req.Content)
	if err == nil {
		err = file.Chmod(mode)
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err == nil && req.Version != "" {
		err = root.Rename(name, req.Path)
	}
	if err != nil {
		_ = root.Remove(name)
		return workspaceError(workspaceUnavailable)
	}
	return workspaceResult{"op": "save", "version": versionOf([]byte(req.Content))}
}
