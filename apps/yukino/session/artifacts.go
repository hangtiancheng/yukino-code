package session

import (
	"encoding/json"
	"regexp"
	"strings"
)

var artifactURI = regexp.MustCompile(`artifact://([A-Za-z0-9_-]{1,128})`)

func (d *document) artifact(id string) (*record, error) {
	a := d.artifacts[id]
	if a == nil || d.remaining < a.Length {
		return nil, invalidRecord
	}
	d.remaining -= a.Length
	return a, nil
}

func (d *document) text(s string) (string, error) {
	if !strings.Contains(s, "artifact://") {
		return s, nil
	}
	var err error
	out := artifactURI.ReplaceAllStringFunc(s, func(ref string) string {
		if err != nil {
			return ""
		}
		var a *record
		a, err = d.artifact(strings.TrimPrefix(ref, "artifact://"))
		if err != nil {
			return ""
		}
		if strings.HasPrefix(a.MimeType, "text/") {
			return string(a.decoded)
		}
		return ref
	})
	return out, err
}

func (d *document) block(v any, depth int) (any, error) {
	if depth > 64 {
		return nil, invalidRecord
	}
	switch item := v.(type) {
	case string:
		return d.text(item)
	case []any:
		for i, child := range item {
			val, err := d.block(child, depth+1)
			if err != nil {
				return nil, err
			}
			item[i] = val
		}
	case map[string]any:
		if id, ok := item["artifactId"].(string); ok && item["type"] == "artifact" {
			a, err := d.artifact(id)
			if err != nil {
				return nil, err
			}
			return map[string]any{"type": "base64", "media_type": a.MimeType, "data": a.Data}, nil
		}
		for k, child := range item {
			val, err := d.block(child, depth+1)
			if err != nil {
				return nil, err
			}
			item[k] = val
		}
	}
	return v, nil
}

func (d *document) hydrate(m *Message) error {
	var err error
	m.Content, err = d.text(m.Content)
	if err != nil {
		return err
	}
	for i, b := range m.ContentBlocks {
		value, err := d.block(b, 0)
		if err != nil {
			return err
		}
		m.ContentBlocks[i] = value.(map[string]any)
	}
	for i := range m.ToolResults {
		r := &m.ToolResults[i]
		if ref := r.Artifact; ref != nil && ref.Path == "" {
			a, err := d.artifact(ref.ID)
			if err != nil || ref.Size != nil && *ref.Size != a.Length || ref.Hash != "" && ref.Hash != a.SHA256 || ref.MimeType != "" && ref.MimeType != a.MimeType {
				return invalidRecord
			}
			if a.MimeType == "application/json" {
				var payload struct {
					Output                    *string
					ContentBlocks, RawContent []any
					StructuredContent         map[string]any
				}
				if json.Unmarshal(a.decoded, &payload) != nil || payload.Output == nil {
					return invalidRecord
				}
				r.Content = *payload.Output
				if payload.ContentBlocks != nil {
					r.ContentBlocks = payload.ContentBlocks
				}
				if payload.RawContent != nil {
					r.RawContent = payload.RawContent
				}
				if payload.StructuredContent != nil {
					r.StructuredContent = payload.StructuredContent
				}
			} else {
				r.Content = string(a.decoded)
			}
		}
		r.Content, err = d.text(r.Content)
		if err != nil {
			return err
		}
		for _, v := range []any{r.ContentBlocks, r.RawContent, r.StructuredContent} {
			if _, err := d.block(v, 0); err != nil {
				return err
			}
		}
	}
	return nil
}
