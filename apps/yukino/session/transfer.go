package session

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/google/uuid"

	"github.com/hangtiancheng/yukino-code/apps/yukino"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

var (
	errUnownedArtifact    = errors.New("Export refuses an unowned persisted-output path.")
	errUnsafeArtifactLink = errors.New("Export refuses symlink or hardlink artifacts.")
	errUnsafeTransferFile = errors.New("Session transfer requires an absolute canonical path, real directories and a regular, unlinked file.")

	sensitiveKeyRe    = regexp.MustCompile(`(?i)(authorization|api[_-]?key|token|secret|password|cookie|credential|environment|^env$)`)
	sensitiveTextRe   = regexp.MustCompile(`(?i)\b(?:Bearer\s+[A-Za-z0-9._~+/-]+=*|(?:sk|sess|ghp|github_pat)[_-][A-Za-z0-9_-]+)|((?:api[_-]?key|token|secret|password|cookie|authorization)["']?\s*[:=]\s*["']?)[^\s,;"']+`)
	absolutePathRe    = regexp.MustCompile(`(?:[A-Za-z]:[\\/]|/(?:Users|home|tmp|private|var|etc)/)[^\s"'<>]+`)
	persistedOutputRe = regexp.MustCompile(`(?s)(<persisted-output>.*?Full content saved to:\n)([^\n]+)(\n)`)
)

const redactedText = "[REDACTED]"

func cloneMap(src map[string]any) map[string]any {
	out := make(map[string]any, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

func redactText(text string) string {
	text = sensitiveTextRe.ReplaceAllString(text, "${1}"+redactedText)
	return absolutePathRe.ReplaceAllString(text, "[local-path]")
}

func isJSONObject(v any) bool {
	switch v.(type) {
	case map[string]any, []any:
		return true
	}
	return false
}

func redactValue(value any) (any, error) {
	if err := boundedJSON(value); err != nil {
		return nil, err
	}
	return mapJSON(value, 0, func(item any) (any, error) {
		switch v := item.(type) {
		case string:
			return redactText(v), nil
		case map[string]any:
			if source, exists := v["source"]; exists && source != nil && isJSONObject(source) {
				return map[string]any{"type": "text", "text": "[REDACTED attachment]"}, nil
			}
			if _, hasMime := v["mimeType"]; hasMime {
				_, hasData := v["data"]
				_, hasBlob := v["blob"]
				if hasData || hasBlob {
					return map[string]any{"type": "text", "text": "[REDACTED attachment]"}, nil
				}
			}
			out := make(map[string]any, len(v))
			for key, child := range v {
				_, number := child.(float64)
				if sensitiveKeyRe.MatchString(key) && !number || key == "signature" || key == "data" && v["type"] == "redacted_thinking" {
					out[key] = redactedText
				} else {
					out[key] = child
				}
			}
			return out, nil
		}
		return item, nil
	})
}

func redactSessionMessage(msg map[string]any) (map[string]any, error) {
	if msg["type"] == "session_runtime_state" {
		return msg, nil
	}
	payload := structuredPayload(msg)
	if msg["role"] == "system" && payload != nil {
		redactedPayload, err := redactValue(payload)
		if err != nil {
			return nil, err
		}
		base := cloneMap(msg)
		base["content"] = ""
		redacted, err := redactValue(base)
		if err != nil {
			return nil, err
		}
		out := redacted.(map[string]any)
		blob, err := json.Marshal(redactedPayload)
		if err != nil {
			return nil, err
		}
		out["content"] = string(blob)
		return out, nil
	}
	redacted, err := redactValue(msg)
	if err != nil {
		return nil, err
	}
	return redacted.(map[string]any), nil
}

// encodeSpillID mirrors encodeURIComponent plus the "*" escape used by
// tool_result spilling, so export resolves the exact on-disk spill name.
func encodeSpillID(id string) string {
	var sb strings.Builder
	for i := 0; i < len(id); i++ {
		b := id[i]
		if b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z' || b >= '0' && b <= '9' ||
			b == '-' || b == '_' || b == '.' || b == '!' || b == '~' || b == '\'' || b == '(' || b == ')' {
			sb.WriteByte(b)
		} else {
			fmt.Fprintf(&sb, "%%%02X", b)
		}
	}
	return strings.ReplaceAll(sb.String(), "*", "%2A")
}

func canonicalStorageRoot() string {
	raw := storage.GetYukinoDir()
	parent, err := utils.CanonicalPath(filepath.Dir(raw), 0)
	if err != nil {
		return raw
	}
	return filepath.Join(parent, filepath.Base(raw))
}

func readVerifiedFile(path string, maxBytes int64) ([]byte, error) {
	f, err := openNoFollow(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	before := detailsOf(info)
	if !info.Mode().IsRegular() || before.nlink != 1 || info.Size() > maxBytes {
		return nil, errUnsafeArtifactLink
	}
	data := make([]byte, info.Size())
	if _, err := io.ReadFull(f, data); err != nil {
		return nil, fmt.Errorf("%w: source changed during export", invalidRecord)
	}
	afterInfo, err := f.Stat()
	if err != nil {
		return nil, err
	}
	after := detailsOf(afterInfo)
	namedInfo, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	named := detailsOf(namedInfo)
	if afterInfo.Size() != info.Size() || after.mtimeNs != before.mtimeNs || after.ctimeNs != before.ctimeNs ||
		named.ino != before.ino || named.dev != before.dev || after.nlink != 1 {
		return nil, fmt.Errorf("%w: source changed during export", invalidRecord)
	}
	return data, nil
}

func ownedSpill(path, directory string) ([]byte, error) {
	absolute := filepath.Clean(path)
	root := filepath.Clean(directory)
	if !filepath.IsAbs(absolute) || !filepath.IsAbs(root) {
		return nil, errors.New("Export refuses an artifact outside its session owner.")
	}
	rel, err := filepath.Rel(root, absolute)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) || filepath.Join(root, rel) != absolute {
		return nil, errors.New("Export refuses an artifact outside its session owner.")
	}
	for current := absolute; current != root; current = filepath.Dir(current) {
		if current == filepath.Dir(current) {
			return nil, errors.New("Export refuses symlink artifacts.")
		}
		info, err := os.Lstat(current)
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, errors.New("Export refuses symlink artifacts.")
		}
	}
	storageRoot := filepath.Clean(storage.GetYukinoDir())
	for current := root; current != storageRoot; current = filepath.Dir(current) {
		if current == filepath.Dir(current) || !utils.IsPathWithin(storageRoot, current) {
			return nil, errUnsafeArtifactLink
		}
		info, err := os.Lstat(current)
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, errUnsafeArtifactLink
		}
	}
	if info, err := os.Lstat(storageRoot); err != nil || info.Mode()&os.ModeSymlink != 0 {
		return nil, errUnsafeArtifactLink
	}
	realAbsolute, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return nil, errUnsafeArtifactLink
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil || realAbsolute != filepath.Join(realRoot, rel) {
		return nil, errUnsafeArtifactLink
	}
	return readVerifiedFile(absolute, maxArtifactBytes)
}

type ExportOptions struct {
	Scope  string
	Format string
	Redact bool
}

type TransferContext struct {
	Cwd         string
	ArtifactDir string
}

func requireID(m map[string]string, id string) (string, error) {
	if v, ok := m[id]; ok {
		return v, nil
	}
	return "", fmt.Errorf("%w: unknown reference %s", invalidRecord, id)
}

func PrepareExport(doc *Document, opts ExportOptions, ctx TransferContext) (*Document, error) {
	if opts.Scope != "active" && opts.Scope != "tree" || opts.Format != "jsonl" && opts.Format != "html" {
		return nil, errors.New("Invalid session export options.")
	}
	var selected []Entry
	if opts.Scope == "active" {
		path, err := doc.ActivePath()
		if err != nil {
			return nil, err
		}
		selected = path
	} else {
		selected = doc.Entries
	}
	selectedIDs := make(map[string]bool, len(selected))
	for _, e := range selected {
		selectedIDs[e.EntryID] = true
	}
	owner, err := storage.SessionPath(doc.Header.SessionID)
	if err != nil {
		return nil, err
	}
	if ctx.ArtifactDir != "" && filepath.Clean(ctx.ArtifactDir) != filepath.Clean(owner) {
		return nil, errUnownedArtifact
	}

	artifacts := map[string]*Artifact{}
	var artifactOrder []*Artifact
	artifactBytes := 0
	includeArtifact := func(a *Artifact) error {
		if artifacts[a.ArtifactID] != nil {
			return nil
		}
		artifactBytes += a.Length
		if artifactBytes > maxArtifactTotalBytes || len(artifacts) >= maxArtifacts {
			return errors.New("Invalid session tool artifact: artifact budget exceeded.")
		}
		artifacts[a.ArtifactID] = a
		artifactOrder = append(artifactOrder, a)
		return nil
	}
	setArtifact := func(a *Artifact) {
		if artifacts[a.ArtifactID] == nil {
			artifactOrder = append(artifactOrder, a)
		}
		artifacts[a.ArtifactID] = a
	}
	addArtifact := func(raw []byte, mime string) (string, error) {
		a, err := makeArtifact(raw, mime)
		if err != nil {
			return "", err
		}
		if err := includeArtifact(a); err != nil {
			return "", err
		}
		return a.ArtifactID, nil
	}

	verifiedCalls := map[string]bool{}
	for _, entry := range doc.Entries {
		msg := doc.rawEntry(entry.EntryID)["message"].(map[string]any)
		payload := structuredPayload(msg)
		target := any(msg)
		if payload != nil {
			target = []any{msg, payload}
		}
		if err := walkJSON(target, 0, func(v any) error {
			if obj, ok := v.(map[string]any); ok {
				if uses, ok := obj["tool_uses"].([]any); ok {
					for _, use := range uses {
						fields, ok := use.(map[string]any)
						id, _ := fields["tool_use_id"].(string)
						if !ok || id == "" {
							return errors.New("Invalid session tool artifact")
						}
						verifiedCalls[id] = true
					}
				}
			}
			return nil
		}); err != nil {
			return nil, err
		}
	}

	spillPath := func(id string) string {
		return filepath.Join(owner, spillDirName, encodeSpillID(id)+spillFileExtension)
	}
	portableText := func(text string) string {
		if ctx.Cwd == "" {
			return text
		}
		text = strings.ReplaceAll(text, ctx.Cwd+string(filepath.Separator), "[workspace]/")
		return strings.ReplaceAll(text, ctx.Cwd, "[workspace]")
	}
	spillIDs := map[string]string{}
	spillSources := map[string]*Artifact{}

	var transformMessage func(map[string]any) (map[string]any, error)
	transformMessage = func(msg map[string]any) (map[string]any, error) {
		msgType, _ := msg["type"].(string)
		if msgType == "branch_summary" {
			var value any
			if json.Unmarshal([]byte(contentString(msg)), &value) != nil {
				return nil, invalidRecord
			}
			transformed, err := mapJSON(value, 0, func(item any) (any, error) {
				if s, ok := item.(string); ok {
					return portableText(s), nil
				}
				return item, nil
			})
			if err != nil {
				return nil, err
			}
			if opts.Redact {
				transformed, err = redactValue(transformed)
				if err != nil {
					return nil, err
				}
			}
			blob, err := json.Marshal(transformed)
			if err != nil {
				return nil, err
			}
			out := cloneMap(msg)
			out["content"] = string(blob)
			return out, nil
		}
		allowedIDs := map[string]bool{}
		if results, ok := msg["tool_results"].([]any); ok {
			for _, r := range results {
				obj, _ := r.(map[string]any)
				id, _ := obj["tool_use_id"].(string)
				allowedIDs[id] = true
			}
		}
		payload := structuredPayload(msg)
		if (msgType == CodeModeRecord || msgType == CodeModeRecovery) && payload != nil {
			if obj, ok := payload.(map[string]any); ok {
				if id, ok := obj["id"].(string); ok && verifiedCalls[id] {
					allowedIDs[id] = true
					if obj["kind"] == "result" {
						if callID, ok := obj["callId"].(float64); ok && callID > 0 && callID == float64(int(callID)) {
							allowedIDs[fmt.Sprintf("%s/c%d", id, int(callID))] = true
						}
					}
				}
			}
		}
		allowedSpills := map[string]bool{}
		for id := range allowedIDs {
			allowedSpills[spillPath(id)] = true
		}
		toolReferences := map[string]map[string]any{}

		scanArtifacts := func(value any) error {
			return walkJSON(value, 0, func(item any) error {
				obj, ok := item.(map[string]any)
				if !ok {
					return nil
				}
				ref, exists := obj["artifact"]
				if !exists || ref == nil {
					return nil
				}
				reference, err := decodeToolArtifact(ref)
				if err != nil {
					return err
				}
				var artifact *Artifact
				if reference.Path != "" {
					if ctx.ArtifactDir == "" || !allowedIDs[reference.ID] || reference.Path != spillPath(reference.ID) {
						return errUnownedArtifact
					}
					known := spillIDs[reference.Path]
					if known != "" {
						artifact = artifacts[known]
						if artifact == nil {
							return invalidRecord
						}
					} else {
						raw, err := ownedSpill(reference.Path, ctx.ArtifactDir)
						if err != nil {
							return err
						}
						mime := reference.MimeType
						if mime == "" {
							mime = "text/plain"
						}
						artifact, err = makeArtifact(raw, mime)
						if err != nil {
							return err
						}
					}
					original := spillSources[reference.Path]
					if original == nil {
						original = artifact
					}
					if reference.Size != nil && *reference.Size != original.Length || reference.Hash != "" && reference.Hash != original.SHA256 || reference.MimeType != "" && reference.MimeType != original.MimeType {
						return errors.New("Invalid session tool artifact: source metadata mismatch.")
					}
					if known == "" {
						spillSources[reference.Path] = original
						if artifact.MimeType == "application/json" {
							embedded := toolArtifactPayload(artifact)
							if err := walkJSON(embedded, 0, func(nested any) error {
								if o, ok := nested.(map[string]any); ok {
									if a, ok := o["artifact"].(map[string]any); ok {
										if _, has := a["path"]; has {
											return errors.New("Invalid session tool artifact: nested host path.")
										}
									}
								}
								return nil
							}); err != nil {
								return err
							}
							if opts.Redact {
								redacted, err := redactValue(embedded)
								if err != nil {
									return err
								}
								blob, err := json.Marshal(redacted)
								if err != nil {
									return err
								}
								na, err := makeArtifact(blob, artifact.MimeType)
								if err != nil {
									return err
								}
								na.ArtifactID = artifact.ArtifactID
								artifact = na
							}
						} else if opts.Redact {
							na, err := makeArtifact([]byte(redactText(string(artifact.Decoded))), "text/plain")
							if err != nil {
								return err
							}
							na.ArtifactID = artifact.ArtifactID
							artifact = na
						}
						if err := includeArtifact(artifact); err != nil {
							return err
						}
						spillIDs[reference.Path] = artifact.ArtifactID
					}
				} else {
					artifact = doc.Artifacts[reference.ID]
					if artifact == nil {
						return fmt.Errorf("%w: unknown reference %s", invalidRecord, reference.ID)
					}
					if reference.MimeType != "" && reference.MimeType != artifact.MimeType || reference.Size != nil && *reference.Size != artifact.Length || reference.Hash != "" && reference.Hash != artifact.SHA256 {
						return errors.New("Invalid session tool artifact: metadata mismatch.")
					}
					if opts.Redact && artifacts[artifact.ArtifactID] == nil {
						embedded := toolArtifactPayload(artifact)
						var raw []byte
						if artifact.MimeType == "application/json" {
							redacted, err := redactValue(embedded)
							if err != nil {
								return err
							}
							raw, err = json.Marshal(redacted)
							if err != nil {
								return err
							}
						} else {
							output := ""
							if obj, ok := embedded.(map[string]any); ok {
								output, _ = obj["output"].(string)
							}
							raw = []byte(redactText(output))
						}
						na, err := makeArtifact(raw, artifact.MimeType)
						if err != nil {
							return err
						}
						na.ArtifactID = artifact.ArtifactID
						artifact = na
					} else if existing := artifacts[artifact.ArtifactID]; existing != nil {
						artifact = existing
					}
					if err := includeArtifact(artifact); err != nil {
						return err
					}
				}
				toolReferences[reference.ID] = map[string]any{"id": artifact.ArtifactID, "mimeType": artifact.MimeType, "size": float64(artifact.Length), "hash": artifact.SHA256}
				return nil
			})
		}
		scanTarget := any(msg)
		if payload != nil {
			scanTarget = []any{msg, payload}
		}
		if err := scanArtifacts(scanTarget); err != nil {
			return nil, err
		}

		rewritePersisted := func(text string) (string, error) {
			matches := persistedOutputRe.FindAllStringSubmatchIndex(text, -1)
			if len(matches) == 0 {
				return text, nil
			}
			var sb strings.Builder
			last := 0
			for _, loc := range matches {
				sb.WriteString(text[last:loc[0]])
				before, path, after := text[loc[2]:loc[3]], text[loc[4]:loc[5]], text[loc[6]:loc[7]]
				if strings.HasPrefix(path, artifactURIPrefix) {
					sb.WriteString(before + path + after)
				} else {
					if ctx.ArtifactDir == "" || !allowedSpills[path] {
						return "", errUnownedArtifact
					}
					id := spillIDs[path]
					if id == "" {
						raw, err := ownedSpill(path, ctx.ArtifactDir)
						if err != nil {
							return "", err
						}
						if opts.Redact {
							raw = []byte(redactText(string(raw)))
						}
						id, err = addArtifact(raw, "text/plain")
						if err != nil {
							return "", err
						}
						spillIDs[path] = id
					}
					sb.WriteString(before + artifactURIPrefix + id + after)
				}
				last = loc[1]
			}
			sb.WriteString(text[last:])
			return sb.String(), nil
		}

		transform := func(item any) (any, error) {
			if obj, ok := item.(map[string]any); ok {
				if ref, ok := obj["artifact"].(map[string]any); ok {
					if id, ok := ref["id"].(string); ok {
						replacement, ok := toolReferences[id]
						if !ok {
							return nil, fmt.Errorf("%w: unknown reference %s", invalidRecord, id)
						}
						out := cloneMap(obj)
						out["artifact"] = replacement
						return out, nil
					}
				}
				if mime, ok := obj["mimeType"].(string); ok {
					_, hasData := obj["data"]
					_, hasBlob := obj["blob"]
					if opts.Redact && (hasData || hasBlob) {
						return map[string]any{"type": "text", "text": "[REDACTED attachment]"}, nil
					}
					if data, ok := obj["data"].(string); ok {
						raw, err := decodeInlineBase64(data)
						if err != nil {
							return nil, err
						}
						id, err := addArtifact(raw, mime)
						if err != nil {
							return nil, err
						}
						out := cloneMap(obj)
						out["data"] = map[string]any{"type": "artifact", "artifactId": id}
						return out, nil
					}
					if blob, ok := obj["blob"].(string); ok {
						raw, err := decodeInlineBase64(blob)
						if err != nil {
							return nil, err
						}
						id, err := addArtifact(raw, mime)
						if err != nil {
							return nil, err
						}
						out := cloneMap(obj)
						out["blob"] = map[string]any{"type": "artifact", "artifactId": id}
						return out, nil
					}
					for _, field := range []string{"data", "blob"} {
						if source, ok := obj[field].(map[string]any); ok && source["type"] == "artifact" {
							if id, ok := source["artifactId"].(string); ok {
								a := doc.Artifacts[id]
								if a == nil {
									return nil, errors.New("Unknown export artifact.")
								}
								setArtifact(a)
							}
						}
					}
				}
				if source, ok := obj["source"].(map[string]any); ok {
					switch source["type"] {
					case "base64", "artifact":
						if opts.Redact {
							return map[string]any{"type": "text", "text": "[REDACTED attachment]"}, nil
						}
						if source["type"] == "base64" {
							data, dataOK := source["data"].(string)
							media, mediaOK := source["media_type"].(string)
							if dataOK && mediaOK {
								raw, err := decodeInlineBase64(data)
								if err != nil {
									return nil, err
								}
								id, err := addArtifact(raw, media)
								if err != nil {
									return nil, err
								}
								out := cloneMap(obj)
								out["source"] = map[string]any{"type": "artifact", "artifactId": id}
								return out, nil
							}
						}
						if source["type"] == "artifact" {
							if id, ok := source["artifactId"].(string); ok {
								a := doc.Artifacts[id]
								if a == nil {
									return nil, errors.New("Unknown export artifact.")
								}
								setArtifact(a)
							}
						}
					}
				}
			}
			if text, ok := item.(string); ok {
				for path, id := range spillIDs {
					text = strings.ReplaceAll(text, path, artifactURIPrefix+id)
				}
				rewritten, err := rewritePersisted(text)
				if err != nil {
					return nil, err
				}
				text = rewritten
				for _, match := range artifactURI.FindAllStringSubmatch(text, -1) {
					a := doc.Artifacts[match[1]]
					if a != nil && artifacts[a.ArtifactID] == nil {
						if opts.Redact {
							var raw []byte
							if strings.HasPrefix(a.MimeType, "text/") {
								raw = []byte(redactText(string(a.Decoded)))
							} else {
								raw = []byte(redactedText)
							}
							na, err := makeArtifact(raw, "text/plain")
							if err != nil {
								return nil, err
							}
							na.ArtifactID = a.ArtifactID
							setArtifact(na)
						} else {
							setArtifact(a)
						}
					}
				}
				text = portableText(text)
				if opts.Redact {
					text = redactText(text)
				}
				return text, nil
			}
			return item, nil
		}

		base := msg
		if payload != nil {
			base = cloneMap(msg)
			base["content"] = ""
		}
		transformedAny, err := mapJSON(base, 0, transform)
		if err != nil {
			return nil, err
		}
		transformed := transformedAny.(map[string]any)
		if msgType == TypeCompactBoundary {
			var rawPayload map[string]any
			if json.Unmarshal([]byte(contentString(msg)), &rawPayload) != nil {
				return nil, invalidRecord
			}
			summary, err := mapJSON(rawPayload["summary"], 0, transform)
			if err != nil {
				return nil, err
			}
			out := map[string]any{"summary": summary}
			if details, ok := rawPayload["details"]; ok {
				d, err := mapJSON(details, 0, transform)
				if err != nil {
					return nil, err
				}
				out["details"] = d
			}
			keep, _ := rawPayload["keep"].([]any)
			keptOut := make([]any, 0, len(keep))
			for _, kept := range keep {
				fields, ok := kept.(map[string]any)
				if !ok {
					return nil, invalidRecord
				}
				km := cloneMap(fields)
				km["timestamp"] = float64(0)
				tm, err := transformMessage(km)
				if err != nil {
					return nil, err
				}
				delete(tm, "timestamp")
				keptOut = append(keptOut, tm)
			}
			out["keep"] = keptOut
			blob, err := json.Marshal(out)
			if err != nil {
				return nil, err
			}
			transformed["content"] = string(blob)
		} else if payload != nil {
			tp, err := mapJSON(payload, 0, transform)
			if err != nil {
				return nil, err
			}
			blob, err := json.Marshal(tp)
			if err != nil {
				return nil, err
			}
			transformed["content"] = string(blob)
		}
		if opts.Redact {
			transformed, err = redactSessionMessage(transformed)
			if err != nil {
				return nil, err
			}
		}
		return transformed, nil
	}

	var records []map[string]any
	push := func(raw map[string]any) {
		raw["revision"] = len(records) + 1
		records = append(records, raw)
	}
	var transformedEntries []map[string]any
	for _, entry := range selected {
		raw := doc.rawEntry(entry.EntryID)
		tm, err := transformMessage(raw["message"].(map[string]any))
		if err != nil {
			return nil, err
		}
		out := cloneMap(raw)
		out["message"] = tm
		transformedEntries = append(transformedEntries, out)
	}
	for _, a := range artifactOrder {
		push(artifactToRaw(a, 0, nil))
	}
	for _, out := range transformedEntries {
		push(out)
	}
	leaf := any(nil)
	if doc.LeafID != "" {
		leaf = doc.LeafID
	}
	push(map[string]any{"type": "active_leaf", "leafId": leaf})
	metadataBlob, err := json.Marshal(doc.Metadata)
	if err != nil {
		return nil, err
	}
	var metadataRaw map[string]any
	if err := json.Unmarshal(metadataBlob, &metadataRaw); err != nil {
		return nil, err
	}
	if opts.Redact {
		redacted, err := redactValue(metadataRaw)
		if err != nil {
			return nil, err
		}
		metadataRaw = redacted.(map[string]any)
	}
	push(map[string]any{"type": "metadata", "metadata": metadataRaw})
	for _, raw := range doc.Records {
		if raw["type"] != "label" {
			continue
		}
		entryID, _ := raw["entryId"].(string)
		if !selectedIDs[entryID] {
			continue
		}
		label, ok := doc.Labels[entryID]
		if !ok {
			continue
		}
		if opts.Redact {
			label = redactText(label)
		}
		push(map[string]any{"type": "label", "entryId": entryID, "label": label})
	}
	return validateRecords(doc.Header, records, true)
}

func CopyDocument(doc *Document, operation, newID string) (*Document, error) {
	if operation != "fork" && operation != "clone" && operation != "import" {
		return nil, errors.New("Invalid session copy operation.")
	}
	header := newHeader(newID)
	var leaf *string
	if doc.LeafID != "" {
		l := doc.LeafID
		leaf = &l
	}
	header.Provenance = &HeaderProvenance{Operation: operation, SessionID: doc.Header.SessionID, LeafID: leaf}
	entryIDs := make(map[string]string, len(doc.Entries))
	for _, e := range doc.Entries {
		entryIDs[e.EntryID] = uuid.NewString()
	}
	artifactIDs := make(map[string]string, len(doc.Artifacts))
	for id := range doc.Artifacts {
		artifactIDs[id] = uuid.NewString()
	}
	callIDs := map[string]string{}
	inputIDs := map[string]string{}
	collect := func(value any) {
		_ = walkJSON(value, 0, func(v any) error {
			if obj, ok := v.(map[string]any); ok {
				if id, ok := obj["tool_use_id"].(string); ok && callIDs[id] == "" {
					callIDs[id] = uuid.NewString()
				}
				if ui, ok := obj["user_input"].(map[string]any); ok {
					if id, ok := ui["id"].(string); ok && inputIDs[id] == "" {
						inputIDs[id] = uuid.NewString()
					}
				}
			}
			return nil
		})
	}
	for _, e := range doc.Entries {
		msg := doc.rawEntry(e.EntryID)["message"].(map[string]any)
		collect(msg)
		if msg["type"] == TypeCompactBoundary {
			var payload any
			if json.Unmarshal([]byte(contentString(msg)), &payload) == nil {
				collect(payload)
			}
		}
	}
	remap := func(item any) (any, error) {
		if text, ok := item.(string); ok {
			if id := entryIDs[text]; id != "" {
				return id, nil
			}
			if id := callIDs[text]; id != "" {
				return id, nil
			}
			if id := inputIDs[text]; id != "" {
				return id, nil
			}
			return artifactURI.ReplaceAllStringFunc(text, func(ref string) string {
				id := strings.TrimPrefix(ref, artifactURIPrefix)
				if mapped := artifactIDs[id]; mapped != "" {
					return artifactURIPrefix + mapped
				}
				return ref
			}), nil
		}
		if obj, ok := item.(map[string]any); ok {
			if obj["type"] == "artifact" {
				if id, ok := obj["artifactId"].(string); ok {
					mapped, err := requireID(artifactIDs, id)
					if err != nil {
						return nil, err
					}
					out := cloneMap(obj)
					out["artifactId"] = mapped
					return out, nil
				}
			}
			if ref, ok := obj["artifact"].(map[string]any); ok {
				if id, ok := ref["id"].(string); ok {
					mapped, err := requireID(artifactIDs, id)
					if err != nil {
						return nil, err
					}
					out := cloneMap(obj)
					nr := cloneMap(ref)
					nr["id"] = mapped
					out["artifact"] = nr
					return out, nil
				}
			}
		}
		return item, nil
	}
	var records []map[string]any
	for _, raw := range doc.Records {
		switch raw["type"] {
		case "artifact":
			id, _ := raw["artifactId"].(string)
			mapped, err := requireID(artifactIDs, id)
			if err != nil {
				return nil, err
			}
			out := cloneMap(raw)
			out["artifactId"] = mapped
			out["provenance"] = ArtifactProvenance{SessionID: doc.Header.SessionID, ArtifactID: id}
			records = append(records, out)
		case "message":
			msg := raw["message"].(map[string]any)
			var remapped any
			if msg["type"] == "session_runtime_state" {
				remapped = cloneMap(msg)
			} else {
				var err error
				remapped, err = mapJSON(msg, 0, remap)
				if err != nil {
					return nil, err
				}
			}
			nm := remapped.(map[string]any)
			if payload := structuredPayload(msg); payload != nil {
				rp, err := mapJSON(payload, 0, remap)
				if err != nil {
					return nil, err
				}
				blob, err := json.Marshal(rp)
				if err != nil {
					return nil, err
				}
				nm = cloneMap(nm)
				nm["content"] = string(blob)
			}
			nm["historical"] = true
			entryID, _ := raw["entryId"].(string)
			mappedEntry, err := requireID(entryIDs, entryID)
			if err != nil {
				return nil, err
			}
			out := cloneMap(raw)
			out["message"] = nm
			out["entryId"] = mappedEntry
			if raw["parentId"] == nil {
				out["parentId"] = nil
			} else {
				parentID, _ := raw["parentId"].(string)
				mappedParent, err := requireID(entryIDs, parentID)
				if err != nil {
					return nil, err
				}
				out["parentId"] = mappedParent
			}
			out["provenance"] = EntryProvenance{SessionID: doc.Header.SessionID, EntryID: entryID}
			records = append(records, out)
		case "active_leaf":
			out := cloneMap(raw)
			if raw["leafId"] == nil {
				out["leafId"] = nil
			} else {
				leafID, _ := raw["leafId"].(string)
				mapped, err := requireID(entryIDs, leafID)
				if err != nil {
					return nil, err
				}
				out["leafId"] = mapped
			}
			records = append(records, out)
		case "label":
			out := cloneMap(raw)
			entryID, _ := raw["entryId"].(string)
			mapped, err := requireID(entryIDs, entryID)
			if err != nil {
				return nil, err
			}
			out["entryId"] = mapped
			records = append(records, out)
		default:
			records = append(records, cloneMap(raw))
		}
	}
	return validateRecords(header, records, true)
}

func ParseImport(serialized string) (*Document, error) {
	if len(serialized) > maxStringBytes {
		return nil, fmt.Errorf("%w: string byte limit exceeded; use stream/file transport", invalidRecord)
	}
	doc, err := ParseJSONL([]byte(serialized), true)
	if err != nil {
		return nil, err
	}
	return PrepareImport(doc)
}

func PrepareImport(doc *Document) (*Document, error) {
	var inspect func(value any) error
	inspect = func(value any) error {
		return walkJSON(value, 0, func(item any) error {
			if obj, ok := item.(map[string]any); ok {
				if ref, exists := obj["artifact"]; exists && ref != nil {
					reference, err := decodeToolArtifact(ref)
					if err != nil {
						return err
					}
					if reference.Path != "" {
						return errors.New("Invalid session tool artifact: imported host paths are forbidden.")
					}
					a := doc.Artifacts[reference.ID]
					if a == nil {
						return fmt.Errorf("%w: unknown reference %s", invalidRecord, reference.ID)
					}
					if err := inspect(toolArtifactPayload(a)); err != nil {
						return err
					}
				}
			}
			if text, ok := item.(string); ok {
				for _, match := range persistedOutputRe.FindAllStringSubmatch(text, -1) {
					if !strings.HasPrefix(match[2], artifactURIPrefix) {
						return errors.New("Imported persisted outputs must use portable artifact IDs.")
					}
				}
			}
			return nil
		})
	}
	for _, e := range doc.Entries {
		msg := doc.rawEntry(e.EntryID)["message"].(map[string]any)
		payload := structuredPayload(msg)
		target := any(msg)
		if payload != nil {
			target = []any{msg, payload}
		}
		if err := inspect(target); err != nil {
			return nil, err
		}
	}
	return CopyDocument(doc, "import", "")
}

// Manager is the storage/tree handle for cross-project session operations. It
// never constructs an agent or starts recorded work.
type Manager struct {
	Cwd          string
	ID           string
	InitialInput string
	doc          *Document
}

func Open(cwd, id string) (*Manager, error) {
	path := SessionFilePath(cwd, id)
	if path == "" {
		return nil, errors.New(storage.InvalidSessionIDError)
	}
	var doc *Document
	err := storage.WithFileSyncLock(path, func() error {
		var err error
		doc, err = loadFullDocument(path)
		return err
	})
	if err != nil {
		return nil, err
	}
	if doc == nil {
		return nil, ErrSessionNotFound
	}
	if doc.Header.SessionID != id {
		return nil, errors.New("Session header identity does not match its storage key.")
	}
	canonical, err := utils.CanonicalPath(cwd, 0)
	if err != nil {
		return nil, err
	}
	return &Manager{Cwd: canonical, ID: id, doc: doc}, nil
}

func (m *Manager) Revision() int       { return m.doc.Revision }
func (m *Manager) LeafID() string      { return m.doc.LeafID }
func (m *Manager) Document() *Document { return m.doc }
func (m *Manager) Metadata() Metadata  { return m.doc.Metadata }

func (m *Manager) Refresh() error {
	path := SessionFilePath(m.Cwd, m.ID)
	return storage.WithFileSyncLock(path, func() error {
		doc, err := loadFullDocument(path)
		if err != nil {
			return err
		}
		if doc == nil || doc.Header.SessionID != m.ID {
			return ErrSessionNotFound
		}
		m.doc = doc
		return nil
	})
}

func transferContextFor(m *Manager) TransferContext {
	ctx := TransferContext{Cwd: m.Cwd}
	if dir, err := storage.SessionPath(m.ID); err == nil {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			ctx.ArtifactDir = dir
		}
	}
	return ctx
}

func (m *Manager) assertSnapshot(expected int) error {
	if m.doc.Revision != expected {
		return &ConflictError{Expected: expected, Actual: m.doc.Revision}
	}
	path := SessionFilePath(m.Cwd, m.ID)
	return storage.WithFileSyncLock(path, func() error {
		doc, err := loadFullDocument(path)
		if err != nil {
			return err
		}
		if doc == nil || doc.Header.SessionID != m.ID {
			return ErrSessionNotFound
		}
		if doc.Revision != expected {
			return &ConflictError{Expected: expected, Actual: doc.Revision}
		}
		return nil
	})
}

func (m *Manager) Fork(entryID string) (*Manager, error) {
	entry := m.doc.entry(entryID)
	if entry == nil || entry.Message.Role != "user" || len(entry.Message.ToolResults) > 0 || entry.Message.UserBash != nil {
		return nil, errors.New("Fork requires an ordinary user entry.")
	}
	selected := *m.doc
	selected.LeafID = entry.ParentID
	if selected.index[selected.LeafID].pending {
		return nil, invalidRecord
	}
	portable, err := PrepareExport(&selected, ExportOptions{Scope: "active", Format: "jsonl"}, transferContextFor(m))
	if err != nil {
		return nil, err
	}
	copied, err := CopyDocument(portable, "fork", "")
	if err != nil {
		return nil, err
	}
	if err := publishDocument(m.Cwd, copied); err != nil {
		return nil, err
	}
	return &Manager{Cwd: m.Cwd, ID: copied.Header.SessionID, doc: copied, InitialInput: entry.Message.Content}, nil
}

func (m *Manager) Clone() (*Manager, error) {
	portable, err := PrepareExport(m.doc, ExportOptions{Scope: "active", Format: "jsonl"}, transferContextFor(m))
	if err != nil {
		return nil, err
	}
	copied, err := CopyDocument(portable, "clone", "")
	if err != nil {
		return nil, err
	}
	if err := publishDocument(m.Cwd, copied); err != nil {
		return nil, err
	}
	return &Manager{Cwd: m.Cwd, ID: copied.Header.SessionID, doc: copied}, nil
}

func (m *Manager) Export(opts ExportOptions) ([]byte, error) {
	revision := m.doc.Revision
	if err := m.assertSnapshot(revision); err != nil {
		return nil, err
	}
	portable, err := PrepareExport(m.doc, opts, transferContextFor(m))
	if err != nil {
		return nil, err
	}
	var data []byte
	if opts.Format == "html" {
		html, err := RenderSessionHTML(portable)
		if err != nil {
			return nil, err
		}
		data = []byte(html)
	} else {
		data, err = SerializeJSONL(portable)
		if err != nil {
			return nil, err
		}
	}
	if err := m.assertSnapshot(revision); err != nil {
		return nil, err
	}
	return data, nil
}

func (m *Manager) ExportFile(path string, opts ExportOptions) error {
	data, err := m.Export(opts)
	if err != nil {
		return err
	}
	return WriteTransferFile(path, data)
}

func Import(cwd, serialized string) (*Manager, error) {
	doc, err := ParseImport(serialized)
	if err != nil {
		return nil, err
	}
	if err := publishDocument(cwd, doc); err != nil {
		return nil, err
	}
	canonical, err := utils.CanonicalPath(cwd, 0)
	if err != nil {
		return nil, err
	}
	return &Manager{Cwd: canonical, ID: doc.Header.SessionID, doc: doc}, nil
}

func ImportFile(cwd, path string) (*Manager, error) {
	data, err := ReadTransferFile(path)
	if err != nil {
		return nil, err
	}
	doc, err := ParseJSONL(data, true)
	if err != nil {
		return nil, err
	}
	doc, err = PrepareImport(doc)
	if err != nil {
		return nil, err
	}
	if err := publishDocument(cwd, doc); err != nil {
		return nil, err
	}
	canonical, err := utils.CanonicalPath(cwd, 0)
	if err != nil {
		return nil, err
	}
	return &Manager{Cwd: canonical, ID: doc.Header.SessionID, doc: doc}, nil
}

type DiagnosticsContext struct {
	ContextWindow      int    `json:"contextWindow"`
	PermissionMode     string `json:"permissionMode"`
	MemoryEnabled      bool   `json:"memoryEnabled"`
	CoordinatorEnabled bool   `json:"coordinatorEnabled"`
	SchemaGeneration   int    `json:"schemaGeneration"`
	ToolCount          int    `json:"toolCount"`
	Purpose            string `json:"purpose,omitempty"`
}

type DiagnosticsOptions struct {
	Version           string
	Configuration     any
	Errors            any
	Statistics        any
	Context           *DiagnosticsContext
	IncludeTranscript bool
}

const (
	diagnosticsMaxBytes = 64 << 10
	diagnosticsMaxText  = 1024
	diagnosticsMaxItems = 64
	diagnosticsMaxNodes = 256
	diagnosticsMaxDepth = 8
	diagnosticsBudget   = 4096
	diagnosticsOmitted  = "[omitted: diagnostics limit or non-data value]"
)

var diagnosticsUsageKeys = map[string]bool{
	"inputTokens": true, "outputTokens": true, "cacheReadInputTokens": true,
	"cacheCreationInputTokens": true, "reasoningTokens": true,
}

func boundedDiagnostics(value any) any {
	nodes := diagnosticsMaxNodes
	characters := diagnosticsBudget
	var text func(string, int) string
	text = func(item string, max int) string {
		runes := []rune(item)
		length := min(len(runes), max, characters)
		if length < 0 {
			length = 0
		}
		characters -= length
		out := redactText(string(runes[:length]))
		if len(runes) > length {
			out += " [truncated]"
		}
		return out
	}
	var walk func(any, int) any
	walk = func(item any, depth int) any {
		nodes--
		if nodes < 0 || depth > diagnosticsMaxDepth {
			return diagnosticsOmitted
		}
		switch v := item.(type) {
		case string:
			return text(v, diagnosticsMaxText)
		case nil, bool:
			return v
		case float64:
			return v
		case []any:
			out := make([]any, 0, min(len(v), diagnosticsMaxItems))
			for i := 0; i < len(v) && i < diagnosticsMaxItems && nodes > 0; i++ {
				out = append(out, walk(v[i], depth+1))
			}
			if len(out) < len(v) {
				out = append(out, diagnosticsOmitted)
			}
			return out
		case map[string]any:
			if source, ok := v["source"]; ok && source != nil && isJSONObject(source) {
				return "[REDACTED attachment]"
			}
			if _, hasMime := v["mimeType"]; hasMime {
				_, hasData := v["data"]
				_, hasBlob := v["blob"]
				if hasData || hasBlob {
					return "[REDACTED attachment]"
				}
			}
			keys := make([]string, 0, len(v))
			for key := range v {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			out := map[string]any{}
			count := 0
			for _, key := range keys {
				if count >= diagnosticsMaxItems || nodes <= 0 || characters <= 0 {
					out["omitted"] = diagnosticsOmitted
					break
				}
				count++
				child := v[key]
				_, number := child.(float64)
				usageCount := diagnosticsUsageKeys[key] && number
				if sensitiveKeyRe.MatchString(key) && !usageCount || key == "signature" || key == "data" && v["type"] == "redacted_thinking" {
					out[text(key, 64)] = redactedText
				} else {
					out[text(key, 64)] = walk(child, depth+1)
				}
			}
			return out
		}
		return diagnosticsOmitted
	}
	return walk(value, 0)
}

func BuildLocalDiagnostics(doc *Document, opts DiagnosticsOptions) (string, error) {
	version := opts.Version
	if version == "" {
		version = yukino.Version()
	}
	report := map[string]any{
		"notice": "Best-effort redaction only. Review free text and attachments before sharing; no data is uploaded.",
		"limits": map[string]any{
			"maxBytes": diagnosticsMaxBytes, "maxItems": diagnosticsMaxItems,
			"maxTextCharacters": diagnosticsMaxText, "boundedPreview": true,
		},
		"version":      version,
		"platform":     runtime.GOOS,
		"architecture": runtime.GOARCH,
		"go":           map[string]any{"version": runtime.Version()},
		"session": map[string]any{
			"id": doc.Header.SessionID, "revision": doc.Revision, "entryCount": len(doc.Entries),
		},
	}
	if opts.Configuration != nil {
		report["configuration"] = opts.Configuration
	}
	if opts.Context != nil {
		report["context"] = opts.Context
	}
	if opts.Errors != nil {
		report["errors"] = opts.Errors
	}
	if opts.Statistics != nil {
		report["statistics"] = opts.Statistics
	}
	if opts.IncludeTranscript {
		path, err := doc.ActivePath()
		if err != nil {
			return "", err
		}
		start := max(0, len(path)-diagnosticsMaxItems)
		var transcript []any
		for _, entry := range path[start:] {
			transcript = append(transcript, entry.Message)
		}
		report["transcript"] = transcript
		report["transcriptOmittedEntries"] = start
	}
	bounded := boundedDiagnostics(report)
	blob, err := json.MarshalIndent(bounded, "", "  ")
	if err != nil {
		return "", err
	}
	if len(blob) > diagnosticsMaxBytes {
		return "", fmt.Errorf("%w: diagnostics byte limit exceeded", invalidRecord)
	}
	return string(blob), nil
}

var htmlEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;", "'", "&#39;")

func escapeHTML(text string) string { return htmlEscaper.Replace(text) }

func htmlPrettyJSON(value any) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(value); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}

func htmlPre(value any) (string, error) {
	text, ok := value.(string)
	if !ok {
		blob, err := htmlPrettyJSON(value)
		if err != nil {
			return "", err
		}
		text = blob
	}
	return "<pre>" + escapeHTML(text) + "</pre>", nil
}

func htmlReadableText(text string) string {
	var sb strings.Builder
	fence := ""
	diff := strings.HasPrefix(text, "diff --git ") || strings.HasPrefix(text, "--- ") || strings.HasPrefix(text, "@@ ")
	if diff {
		sb.WriteString(`<div class="code-section"><div class="code-label">Diff</div><pre><code>`)
	} else {
		sb.WriteString("<pre>")
	}
	bareDiff := diff
	for start := 0; start < len(text); {
		end := len(text)
		if newline := strings.IndexByte(text[start:], '\n'); newline >= 0 {
			end = start + newline + 1
		}
		line := text[start:end]
		preview := utils.TruncateUTF16(line, 128)
		var match []string
		if utils.UTF16Len(line) <= 128 {
			match = sessionViewerFenceRe.FindStringSubmatch(strings.TrimRightFunc(preview, unicode.IsSpace))
		}
		if !bareDiff && match != nil && (fence == "" || strings.HasPrefix(match[1], fence[:1]) && len(match[1]) >= len(fence) && match[2] == "") {
			if fence != "" {
				sb.WriteString("</code></pre></div><pre>")
				fence = ""
				diff = false
			} else {
				fence = match[1]
				diff = match[2] == "diff" || match[2] == "patch"
				label := match[2]
				if label == "" {
					label = "Code"
				}
				sb.WriteString(`</pre><div class="code-section"><div class="code-label">` + escapeHTML(label) + `</div><pre><code>`)
			}
		} else {
			style := ""
			if diff {
				switch {
				case strings.HasPrefix(preview, "+"):
					style = "diff-add"
				case strings.HasPrefix(preview, "-"):
					style = "diff-remove"
				case sessionViewerDiffMetaRe.MatchString(preview):
					style = "diff-meta"
				}
			}
			if style != "" {
				sb.WriteString(`<span class="` + style + `">`)
			}
			sb.WriteString(escapeHTML(line))
			if style != "" {
				sb.WriteString("</span>")
			}
		}
		start = end
	}
	if fence != "" || bareDiff {
		sb.WriteString("</code></pre></div>")
	} else {
		sb.WriteString("</pre>")
	}
	return sb.String()
}

func htmlReadableContent(value any) (string, error) {
	switch v := value.(type) {
	case string:
		return htmlReadableText(v), nil
	case []any:
		var sb strings.Builder
		for _, raw := range v {
			if block, ok := raw.(map[string]any); ok && block["type"] == "text" {
				if text, ok := block["text"].(string); ok {
					sb.WriteString(htmlReadableText(text))
					continue
				}
			}
			part, err := htmlPre(raw)
			if err != nil {
				return "", err
			}
			sb.WriteString(part)
		}
		return sb.String(), nil
	default:
		return htmlPre(value)
	}
}

func htmlSection(title string, value any, open bool) (string, error) {
	details := "<details>"
	if open {
		details = "<details open>"
	}
	content, err := htmlReadableContent(value)
	if err != nil {
		return "", err
	}
	return details + "<summary>" + escapeHTML(title) + "</summary>" + content + "</details>", nil
}

func viewerKind(raw map[string]any) string {
	if raw["type"] == TypeRuntimeState {
		return "schema"
	}
	if raw["user_bash"] != nil {
		return "shell"
	}
	if uses, ok := raw["tool_uses"].([]any); ok && len(uses) > 0 {
		return "tools"
	}
	if results, ok := raw["tool_results"].([]any); ok && len(results) > 0 {
		return "tools"
	}
	if raw["type"] == CodeModeRecord || raw["type"] == CodeModeRecovery {
		return "tools"
	}
	return "message"
}

func htmlRenderEntry(entry Entry, raw map[string]any, doc *Document, current bool) (string, error) {
	var sb strings.Builder
	id := entry.EntryID
	role, _ := raw["role"].(string)
	typ, _ := raw["type"].(string)
	historical, _ := raw["historical"].(bool)
	origin, originText := "current", "Current-session record"
	if historical {
		origin, originText = "historical", "Historical / imported record"
	}
	sb.WriteString(`<article id="entry-` + escapeHTML(id) + `" data-origin="` + origin + `" data-kind="` + viewerKind(raw) + `"><h2>` + escapeHTML(role))
	if label := doc.Labels[id]; label != "" {
		sb.WriteString(" · " + escapeHTML(label))
	}
	sb.WriteString("</h2><small>" + escapeHTML(id) + " · parent: ")
	if entry.ParentID != "" {
		sb.WriteString(`<a href="#entry-` + escapeHTML(entry.ParentID) + `">` + escapeHTML(entry.ParentID) + `</a>`)
	} else {
		sb.WriteString("root")
	}
	sb.WriteString(" · " + originText)
	if current {
		sb.WriteString(" · active branch")
	} else {
		sb.WriteString(" · other branch")
	}
	if doc.LeafID == id {
		sb.WriteString(" · selected leaf")
	}
	sb.WriteString("</small>")
	if typ == TypeRuntimeState {
		section, err := htmlSection(RuntimeStateLabel+" / schema snapshot (inert)", raw["state"], true)
		if err != nil {
			return "", err
		}
		sb.WriteString(section)
	} else {
		title := typ
		if title == "" {
			title = "Message / code / diff"
		}
		section, err := htmlSection(title, raw["content"], true)
		if err != nil {
			return "", err
		}
		sb.WriteString(section)
	}
	if blocks, ok := raw["thinking_blocks"].([]any); ok && len(blocks) > 0 {
		sb.WriteString("<details><summary>Thinking</summary>")
		for _, rawBlock := range blocks {
			block, _ := rawBlock.(map[string]any)
			text := "[Opaque redacted thinking — not displayed]"
			if block["type"] == "thinking" {
				if thinking, ok := block["thinking"].(string); ok {
					text = thinking
				}
			}
			sb.WriteString(htmlReadableText(text))
		}
		sb.WriteString("</details>")
	}
	if uses, ok := raw["tool_uses"].([]any); ok && len(uses) > 0 {
		section, err := htmlSection("Tool calls (inert data)", uses, false)
		if err != nil {
			return "", err
		}
		sb.WriteString(section)
	}
	if results, ok := raw["tool_results"].([]any); ok {
		for _, rawResult := range results {
			result, _ := rawResult.(map[string]any)
			toolUseID, _ := result["tool_use_id"].(string)
			section, err := htmlSection("Tool result · "+toolUseID, result["content"], true)
			if err != nil {
				return "", err
			}
			sb.WriteString(section)
			metadata := make(map[string]any, len(result))
			for key, value := range result {
				if key != "content" {
					metadata[key] = value
				}
			}
			section, err = htmlSection("Tool result metadata / schema / attachments (inert)", metadata, false)
			if err != nil {
				return "", err
			}
			sb.WriteString(section)
		}
	}
	if bash, ok := raw["user_bash"].(map[string]any); ok {
		command, _ := bash["command"].(string)
		section, err := htmlSection("Shell command (not executed)", command, false)
		if err != nil {
			return "", err
		}
		sb.WriteString(section)
		output, _ := bash["output"].(string)
		section, err = htmlSection("Shell output / diff", output, true)
		if err != nil {
			return "", err
		}
		sb.WriteString(section)
	}
	sb.WriteString("</article>")
	return sb.String(), nil
}

// RenderSessionHTML renders a portable export document as a self-contained inert
// HTML viewer with the fixed CSP-hashed script (TS renderSessionHtml).
func RenderSessionHTML(doc *Document) (string, error) {
	path, err := doc.ActivePath()
	if err != nil {
		return "", err
	}
	currentPath := make(map[string]bool, len(path))
	for _, entry := range path {
		currentPath[entry.EntryID] = true
	}
	rawMessages := make(map[string]map[string]any, len(doc.Entries))
	for _, raw := range doc.Records {
		if raw["type"] == "message" {
			if id, ok := raw["entryId"].(string); ok {
				rawMessages[id], _ = raw["message"].(map[string]any)
			}
		}
	}
	children := map[string][]Entry{}
	for _, entry := range doc.Entries {
		children[entry.ParentID] = append(children[entry.ParentID], entry)
	}
	name := doc.Metadata.Name
	if name == "" {
		name = "Yukino session"
	}
	var sb strings.Builder
	write := func(text string) error {
		sb.WriteString(text)
		if sb.Len() > maxStreamBytes {
			return fmt.Errorf("%w: byte limit exceeded", invalidRecord)
		}
		return nil
	}
	head := `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="` + escapeHTML(SessionExportCSP) + `"><meta name="referrer" content="no-referrer"><meta name="viewport" content="width=device-width,initial-scale=1"><title>` + escapeHTML(name) + `</title><style>` + sessionViewerStyle + `</style></head><body><h1>` + escapeHTML(name) + `</h1><p>` + escapeHTML(exportRedactionNotice) + `</p><p>Offline viewer. Transcript, schema, shell commands and attachments are inert data. Recorded costs are not new spending.</p><div class="controls"><label>Branch<select id="viewer-branch"><option value="">All branches</option>`
	if err := write(head); err != nil {
		return "", err
	}
	for _, entry := range doc.Entries {
		if len(children[entry.EntryID]) > 0 && entry.EntryID != doc.LeafID {
			continue
		}
		label := doc.Labels[entry.EntryID]
		if label == "" {
			label = entry.EntryID
		}
		branch := "Branch"
		if entry.EntryID == doc.LeafID {
			branch = "Active branch"
		}
		if err := write(`<option value="` + escapeHTML(entry.EntryID) + `">` + branch + ` · ` + escapeHTML(label) + `</option>`); err != nil {
			return "", err
		}
	}
	controls := `</select></label><label>Record origin<select id="viewer-origin"><option value="all">All records</option><option value="current">Current session</option><option value="historical">Historical / imported</option></select></label><label>Sections<select id="viewer-kind"><option value="all">All sections</option><option value="message">Messages / code / diff</option><option value="schema">Runtime / schema</option><option value="tools">Tool records</option><option value="shell">Shell records</option></select></label><label>Search<input id="viewer-search" type="search" maxlength="512" placeholder="Search inert transcript text"></label></div><p id="viewer-status" role="status"></p><noscript>Filtering requires the fixed offline viewer script. All entries remain readable without it.</noscript><details open><summary>Session tree · `
	if err := write(controls); err != nil {
		return "", err
	}
	if err := write(strconv.Itoa(len(doc.Entries))); err != nil {
		return "", err
	}
	if err := write(` entries</summary><button id="viewer-collapse" type="button">Collapse all</button> <button id="viewer-expand" type="button">Expand all</button><ul class="tree">`); err != nil {
		return "", err
	}
	type treeItem struct {
		entry Entry
		depth int
	}
	var stack []treeItem
	roots := children[""]
	for i := len(roots) - 1; i >= 0; i-- {
		stack = append(stack, treeItem{roots[i], 0})
	}
	for len(stack) > 0 {
		item := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		entry := item.entry
		descendants := children[entry.EntryID]
		raw := rawMessages[entry.EntryID]
		row := `<li class="tree-row" data-tree-entry="` + escapeHTML(entry.EntryID) + `" data-parent="` + escapeHTML(entry.ParentID) + `" data-depth="` + strconv.Itoa(item.depth) + `" data-current="` + strconv.FormatBool(currentPath[entry.EntryID]) + `" style="--depth:` + strconv.Itoa(min(item.depth, sessionViewerMaxIndent)) + `">`
		if len(descendants) > 0 {
			row += `<button type="button" aria-expanded="true">Collapse</button> `
		}
		anchor := doc.Labels[entry.EntryID]
		if anchor == "" {
			anchor = entry.Message.Role + ": " + entry.EntryID
		}
		row += `<a href="#entry-` + escapeHTML(entry.EntryID) + `">` + escapeHTML(anchor) + `</a> <span class="badge">` + escapeHTML(viewerKind(raw)) + ` · `
		if entry.Message.Historical {
			row += "historical"
		} else {
			row += "current"
		}
		if doc.LeafID == entry.EntryID {
			row += " · selected leaf"
		}
		row += "</span></li>"
		if err := write(row); err != nil {
			return "", err
		}
		for i := len(descendants) - 1; i >= 0; i-- {
			stack = append(stack, treeItem{descendants[i], item.depth + 1})
		}
	}
	if err := write("</ul></details>"); err != nil {
		return "", err
	}
	for _, entry := range doc.Entries {
		article, err := htmlRenderEntry(entry, rawMessages[entry.EntryID], doc, currentPath[entry.EntryID])
		if err != nil {
			return "", err
		}
		if err := write(article); err != nil {
			return "", err
		}
	}
	if err := write("<h2>Attachments (inert, not searched)</h2>"); err != nil {
		return "", err
	}
	for _, raw := range doc.Records {
		if raw["type"] != "artifact" {
			continue
		}
		id, _ := raw["artifactId"].(string)
		artifact := doc.Artifacts[id]
		if artifact == nil {
			continue
		}
		hashPre, err := htmlPre(artifact.SHA256)
		if err != nil {
			return "", err
		}
		if err := write(`<details><summary>Artifact ` + escapeHTML(artifact.ArtifactID) + ` · ` + escapeHTML(artifact.MimeType) + ` · ` + strconv.Itoa(artifact.Length) + ` bytes</summary>` + hashPre); err != nil {
			return "", err
		}
		switch {
		case strings.HasPrefix(artifact.MimeType, "text/") || artifact.MimeType == "application/json":
			contentPre, err := htmlPre(string(artifact.Decoded))
			if err != nil {
				return "", err
			}
			if err := write(contentPre); err != nil {
				return "", err
			}
		case artifact.MimeType == "image/png" || artifact.MimeType == "image/jpeg" || artifact.MimeType == "image/webp" || artifact.MimeType == "image/gif":
			if err := write(`<img alt="Session attachment" src="data:` + escapeHTML(artifact.MimeType) + `;base64,` + artifact.Data + `" loading="lazy">`); err != nil {
				return "", err
			}
		default:
			if err := write("<p>Binary attachment (not executed).</p>"); err != nil {
				return "", err
			}
		}
		if err := write("</details>"); err != nil {
			return "", err
		}
	}
	if err := write("<script>"); err != nil {
		return "", err
	}
	if err := write(sessionViewerScript); err != nil {
		return "", err
	}
	if err := write("</script></body></html>"); err != nil {
		return "", err
	}
	return sb.String(), nil
}
