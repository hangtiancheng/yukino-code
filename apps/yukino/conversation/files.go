package conversation

import (
	"encoding/json"
	"errors"
	"maps"
	"path"
	"slices"
	"strings"
)

type FileOperations struct {
	ReadFiles     []string `json:"readFiles"`
	ModifiedFiles []string `json:"modifiedFiles"`
}

func normalizedFile(name string) string {
	if name == "" || strings.ContainsRune(name, 0) {
		return ""
	}
	if strings.HasPrefix(name, "/") {
		return path.Clean(name)
	}
	normalized := strings.ReplaceAll(name, "\\", "/")
	if len(normalized) >= 3 && normalized[1:3] == ":/" && (normalized[0] >= 'a' && normalized[0] <= 'z' || normalized[0] >= 'A' && normalized[0] <= 'Z') {
		return name[:2] + strings.ReplaceAll(path.Clean(normalized[2:]), "/", "\\")
	}
	if strings.HasPrefix(normalized, "/") {
		return strings.ReplaceAll(path.Clean(normalized), "/", "\\")
	}
	for _, prefix := range []string{"[workspace]", "[local-path]"} {
		if name == prefix {
			return name
		}
		if strings.HasPrefix(normalized, prefix+"/") {
			clean := path.Clean(normalized)
			if clean == prefix || strings.HasPrefix(clean, prefix+"/") {
				return clean
			}
		}
	}
	return ""
}

func normalizeNames[T any](names []T) []string {
	if names == nil {
		return nil
	}
	out := make([]string, len(names))
	for i, raw := range names {
		name, _ := any(raw).(string)
		out[i] = normalizedFile(name)
		if out[i] == "" {
			return nil
		}
	}
	return out
}

func normalizedFiles(v any) []string {
	switch names := v.(type) {
	case []string:
		return normalizeNames(names)
	case []any:
		return normalizeNames(names)
	}
	return nil
}

func (ops *FileOperations) UnmarshalJSON(data []byte) error {
	var fields map[string]any
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	parsed := parseFileOperations(fields)
	if parsed == nil {
		return errors.New("invalid file operations")
	}
	*ops = *parsed
	return nil
}

func DeclaredFileOperations(content map[string]any) *FileOperations {
	return parseFileOperations(content["fileOperations"])
}

func parseFileOperations(value any) *FileOperations {
	var read, modified any
	switch v := value.(type) {
	case map[string]any:
		if len(v) != 2 {
			return nil
		}
		read, modified = v["readFiles"], v["modifiedFiles"]
	case *FileOperations:
		if v == nil {
			return nil
		}
		read, modified = v.ReadFiles, v.ModifiedFiles
	default:
		return nil
	}
	ops := &FileOperations{ReadFiles: normalizedFiles(read), ModifiedFiles: normalizedFiles(modified)}
	if ops.ReadFiles == nil || ops.ModifiedFiles == nil {
		return nil
	}
	return ops
}

func CollectFileOperations(messages []Message) *FileOperations {
	read, modified := map[string]bool{}, map[string]bool{}
	add := func(ops *FileOperations) {
		if ops == nil {
			return
		}
		for _, name := range ops.ReadFiles {
			read[name] = true
		}
		for _, name := range ops.ModifiedFiles {
			modified[name] = true
		}
	}
	for i := range messages {
		if ops := messages[i].FileOperations; ops != nil {
			add(parseFileOperations(ops))
		}
		for _, result := range messages[i].ToolResults {
			add(DeclaredFileOperations(result.StructuredContent))
		}
	}
	for name := range modified {
		delete(read, name)
	}
	sorted := func(files map[string]bool) []string {
		if len(files) == 0 {
			return []string{}
		}
		return slices.Sorted(maps.Keys(files))
	}
	return &FileOperations{ReadFiles: sorted(read), ModifiedFiles: sorted(modified)}
}

func (ops *FileOperations) Summary() string {
	if ops == nil || len(ops.ReadFiles)+len(ops.ModifiedFiles) == 0 {
		return ""
	}
	data, _ := json.Marshal(ops)
	return "\n\n<file-operations>\n" + string(data) + "\n</file-operations>"
}
