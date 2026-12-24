package session

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"unicode"

	"github.com/rivo/uniseg"
	"golang.org/x/text/unicode/norm"

	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

func normalizeSearch(s string) string { return strings.ToLower(norm.NFC.String(s)) }

func NormalizeTags(input []string) ([]string, error) {
	tags := make([]string, 0, len(input))
	if len(input) > 64 {
		return nil, errors.New("too many session tags")
	}
	seen := make(map[string]bool, len(input))
	for _, s := range input {
		tag := norm.NFC.String(strings.TrimSpace(s))
		if tag == "" || !validMetadataText(tag) || strings.IndexFunc(tag, unicode.IsControl) >= 0 {
			return nil, errors.New("invalid session tag")
		}
		key := normalizeSearch(tag)
		if !seen[key] {
			seen[key] = true
			tags = append(tags, tag)
		}
	}
	return tags, nil
}

func ReadMetadata(cwd, id string) (Metadata, error) {
	doc, err := loadDocument(SessionFilePath(cwd, id))
	if err != nil || doc == nil {
		return Metadata{}, err
	}
	return doc.metadata, nil
}

func ResumeTarget(cwd, raw string) (string, error) {
	cmd, err := ParseResumeCommand(raw)
	if err != nil {
		return "", err
	}
	if cmd.Action != "resume" {
		return "", errors.New(storage.InvalidSessionIDError)
	}
	target := cmd.Target
	opts := RestorationOptions{Copy: target.Copy, Destination: target.Destination}
	canonical, err := utils.CanonicalPath(cwd, 0)
	if err != nil {
		return "", err
	}
	sourceCwd := canonical
	if target.Cwd != "" {
		sourceCwd, err = utils.CanonicalPath(target.Cwd, 0)
		if err != nil {
			return "", err
		}
	}
	if sourceCwd == canonical && !opts.Copy && opts.Destination == "" {
		return target.ID, nil
	}
	source, err := Open(sourceCwd, target.ID)
	if err != nil {
		return "", err
	}
	if opts.Copy && opts.Destination == "" {
		opts.Destination = canonical
	}
	prepared, err := PrepareRestoration(source, canonical, opts)
	if err != nil {
		return "", err
	}
	restored, err := RestoreCopy(prepared)
	if err != nil {
		return "", err
	}
	return restored.ID, nil
}

type SessionFilterOptions struct {
	Cwd             string
	Query           string
	Tags            []string
	ProjectKey      string
	AllProjects     bool
	IncludeArchived bool
}

type SessionPickerRow struct {
	ID         string   `json:"id"`
	SessionID  string   `json:"sessionId"`
	Cwd        string   `json:"cwd"`
	ProjectKey string   `json:"projectKey"`
	Label      string   `json:"label"`
	Detail     string   `json:"detail"`
	Tags       []string `json:"tags"`
	Archived   bool     `json:"archived"`
}

const MaxSessionSearchChars = 512

func sessionSearchTerms(query string) ([]string, error) {
	if !validText(query, MaxSessionSearchChars) {
		return nil, errors.New("Session search exceeds 512 characters.")
	}
	terms := strings.Fields(normalizeSearch(query))
	if len(terms) > 32 {
		return nil, errors.New("Session search exceeds 32 terms.")
	}
	return terms, nil
}

func FilterProjectSessions(sessions []ProjectSessionInfo, opts SessionFilterOptions) ([]ProjectSessionInfo, error) {
	terms, err := sessionSearchTerms(opts.Query)
	if err != nil {
		return nil, err
	}
	for _, term := range terms {
		if term == "name:" || term == "tag:" || term == "project:" {
			return nil, errors.New("Session search filters require a value.")
		}
	}
	tags, err := NormalizeTags(opts.Tags)
	if err != nil {
		return nil, err
	}
	wantedTags := make([]string, len(tags))
	for i, tag := range tags {
		wantedTags[i] = normalizeSearch(tag)
	}
	cwd, err := utils.CanonicalPath(opts.Cwd, 0)
	if err != nil {
		return nil, err
	}
	paths := map[string]string{}
	var results []ProjectSessionInfo
	for _, s := range sessions {
		if s.MessageCount == 0 && s.FirstMessage == "" && s.Error == "" && s.Name == "" && len(s.Tags) == 0 && !s.Archived {
			continue
		}
		if s.Archived && !opts.IncludeArchived {
			continue
		}
		if opts.ProjectKey != "" {
			if s.ProjectKey != opts.ProjectKey {
				continue
			}
		} else if !opts.AllProjects && s.Cwd != cwd {
			sessionCwd, ok := paths[s.Cwd]
			if !ok {
				sessionCwd, _ = utils.CanonicalPath(s.Cwd, 0)
				paths[s.Cwd] = sessionCwd
			}
			if sessionCwd != cwd {
				continue
			}
		}
		if len(wantedTags) == 0 && len(terms) == 0 {
			results = append(results, s)
			continue
		}
		name := normalizeSearch(s.Name)
		sessionTags := make([]string, len(s.Tags))
		for i, tag := range s.Tags {
			sessionTags[i] = normalizeSearch(tag)
		}
		allTags := true
		for _, tag := range wantedTags {
			if !slices.Contains(sessionTags, tag) {
				allTags = false
				break
			}
		}
		if !allTags {
			continue
		}
		project := normalizeSearch(s.Cwd + " " + s.ProjectKey)
		searchable := normalizeSearch(s.ID + " " + s.FirstMessage + " " + name + " " + strings.Join(sessionTags, " ") + " " + project)
		match := true
		for _, term := range terms {
			switch {
			case strings.HasPrefix(term, "name:"):
				match = strings.Contains(name, strings.TrimPrefix(term, "name:"))
			case strings.HasPrefix(term, "tag:"):
				match = slices.Contains(sessionTags, strings.TrimPrefix(term, "tag:"))
			case strings.HasPrefix(term, "project:"):
				match = strings.Contains(project, strings.TrimPrefix(term, "project:"))
			default:
				match = strings.Contains(searchable, term)
			}
			if !match {
				break
			}
		}
		if match {
			results = append(results, s)
		}
	}
	return results, nil
}

// PickerSessions lists rows for the resume picker: every registered project when
// AllProjects/ProjectKey is set, otherwise the current project.
func PickerSessions(opts SessionFilterOptions) []ProjectSessionInfo {
	if opts.AllProjects || opts.ProjectKey != "" {
		return ListAllSessions()
	}
	canonical, err := utils.CanonicalPath(opts.Cwd, 0)
	if err != nil {
		return nil
	}
	key, err := storage.ProjectKey(canonical)
	if err != nil {
		return nil
	}
	var rows []ProjectSessionInfo
	for _, s := range ListSessions(canonical) {
		rows = append(rows, ProjectSessionInfo{SessionInfo: s, Cwd: canonical, ProjectKey: key})
	}
	return rows
}

func SessionPickerRows(sessions []ProjectSessionInfo, opts SessionFilterOptions) ([]SessionPickerRow, error) {
	filtered, err := FilterProjectSessions(sessions, opts)
	if err != nil {
		return nil, err
	}
	rows := make([]SessionPickerRow, 0, len(filtered))
	for _, s := range filtered {
		tags := slices.Clone(s.Tags)
		label := strings.TrimSpace(s.Name)
		if label == "" {
			label = s.FirstMessage
		}
		if label == "" {
			label = s.ID
		}
		detail := []string{s.Cwd, fmt.Sprintf("%d messages", s.MessageCount)}
		for _, tag := range tags {
			detail = append(detail, "#"+tag)
		}
		if s.Archived {
			detail = append(detail, "archived")
		}
		rows = append(rows, SessionPickerRow{
			ID:         s.ProjectKey + ":" + s.ID,
			SessionID:  s.ID,
			Cwd:        s.Cwd,
			ProjectKey: s.ProjectKey,
			Label:      label,
			Detail:     strings.Join(detail, " · "),
			Tags:       tags,
			Archived:   s.Archived,
		})
	}
	return rows, nil
}

type ResumeTargetPayload struct {
	ID          string `json:"id"`
	Cwd         string `json:"cwd,omitempty"`
	Destination string `json:"destination,omitempty"`
	Copy        bool   `json:"copy,omitempty"`
}

type ResumeCommand struct {
	Action          string
	Target          ResumeTargetPayload
	AllProjects     bool
	IncludeArchived bool
	Query           string
}

func ParseResumeCommand(args string) (*ResumeCommand, error) {
	if !validText(args, 4096) {
		return nil, errors.New("Session resume command is too long")
	}
	text := strings.TrimSpace(args)
	if strings.HasPrefix(text, "{") {
		var fields map[string]any
		if json.Unmarshal([]byte(text), &fields) != nil {
			return nil, errors.New("invalid session target")
		}
		var target ResumeTargetPayload
		for key, value := range fields {
			switch key {
			case "id":
				target.ID, _ = value.(string)
			case "cwd", "destination":
				dir, ok := value.(string)
				if !ok || !filepath.IsAbs(dir) {
					return nil, errors.New("invalid session target")
				}
				if key == "cwd" {
					target.Cwd = dir
				} else {
					target.Destination = dir
				}
			case "copy":
				copy, ok := value.(bool)
				if !ok {
					return nil, errors.New("invalid session target")
				}
				target.Copy = copy
			default:
				return nil, errors.New("invalid session target")
			}
		}
		if !storage.SessionIDRe.MatchString(target.ID) || len(target.ID) > 128 {
			return nil, errors.New(storage.InvalidSessionIDError)
		}
		return &ResumeCommand{Action: "resume", Target: target}, nil
	}
	if text != "" && !strings.HasPrefix(text, "--") {
		if !storage.SessionIDRe.MatchString(text) || len(text) > 128 {
			return nil, errors.New(storage.InvalidSessionIDError)
		}
		return &ResumeCommand{Action: "resume", Target: ResumeTargetPayload{ID: text}}, nil
	}
	cmd := &ResumeCommand{Action: "picker"}
	var query []string
	for _, part := range strings.Fields(text) {
		switch {
		case part == "--all":
			cmd.AllProjects = true
		case part == "--archived":
			cmd.IncludeArchived = true
		case strings.HasPrefix(part, "--"):
			return nil, errors.New("Usage: /resume [--all] [--archived] [query], /resume <id>, or /resume <JSON target>")
		default:
			query = append(query, part)
		}
	}
	search := strings.Join(query, " ")
	if !validText(search, MaxSessionSearchChars) {
		return nil, errors.New("Session search is too long")
	}
	if _, err := sessionSearchTerms(search); err != nil {
		return nil, err
	}
	cmd.Query = search
	return cmd, nil
}

type NameSuggestionToken struct {
	SessionID   string  `json:"sessionId"`
	Cwd         string  `json:"cwd"`
	Revision    int     `json:"revision"`
	CurrentName *string `json:"currentName"`
}

type NameSuggestionPreview struct {
	Name  string              `json:"name"`
	Token NameSuggestionToken `json:"token"`
}

func collapseWhitespace(s string) string {
	var sb strings.Builder
	inSpace := false
	for _, r := range s {
		if unicode.IsSpace(r) {
			if !inSpace {
				sb.WriteByte(' ')
				inSpace = true
			}
		} else {
			sb.WriteRune(r)
			inSpace = false
		}
	}
	return sb.String()
}

func suggestedName(doc *Document) string {
	var entry *Entry
	for i := range doc.Entries {
		m := doc.Entries[i].Message
		if m.Role == "user" && m.UserInput != nil && m.Type == "" && len(m.ToolResults) == 0 && m.UserBash == nil {
			entry = &doc.Entries[i]
			break
		}
	}
	if entry == nil {
		return ""
	}
	input := ""
	if entry.Message.ContentBlocks == nil {
		input = utils.TruncateUTF16(entry.Message.Content, 4096)
	} else {
		for _, block := range entry.Message.ContentBlocks {
			if block["type"] != "text" {
				continue
			}
			text, ok := block["text"].(string)
			if !ok {
				continue
			}
			remaining := 4096 - utils.UTF16Len(input)
			if remaining <= 0 {
				break
			}
			separator := ""
			if input != "" {
				separator = "\n"
			}
			input += separator + utils.TruncateUTF16(text, remaining-utils.UTF16Len(separator))
		}
	}
	text := strings.TrimSpace(collapseWhitespace(norm.NFC.String(utils.PlainTerminalText(input))))
	if text == "" {
		return ""
	}
	var segments []string
	length := 0
	graphemes := uniseg.NewGraphemes(text)
	for graphemes.Next() {
		segment := graphemes.Str()
		segLen := utils.UTF16Len(segment)
		if len(segments) == 64 || length+segLen > 256 {
			for len(segments) > 0 && (len(segments) >= 64 || length+1 > 256) {
				popped := segments[len(segments)-1]
				segments = segments[:len(segments)-1]
				length -= utils.UTF16Len(popped)
			}
			if len(segments) == 0 {
				return ""
			}
			return strings.TrimRightFunc(strings.Join(segments, ""), unicode.IsSpace) + "…"
		}
		segments = append(segments, segment)
		length += segLen
	}
	return strings.Join(segments, "")
}

func PreviewNameSuggestion(cwd, id string) (*NameSuggestionPreview, error) {
	m, err := Open(cwd, id)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(m.doc.Metadata.Name) != "" {
		return nil, nil
	}
	name := suggestedName(m.doc)
	if name == "" {
		return nil, nil
	}
	var currentName *string
	if m.doc.Metadata.Name != "" {
		n := m.doc.Metadata.Name
		currentName = &n
	}
	return &NameSuggestionPreview{Name: name, Token: NameSuggestionToken{SessionID: m.ID, Cwd: m.Cwd, Revision: m.doc.Revision, CurrentName: currentName}}, nil
}

func ApplyNameSuggestion(cwd, id string, preview NameSuggestionPreview) (bool, error) {
	m, err := Open(cwd, id)
	if err != nil {
		return false, err
	}
	var currentName *string
	if m.doc.Metadata.Name != "" {
		n := m.doc.Metadata.Name
		currentName = &n
	}
	if m.ID != preview.Token.SessionID || m.Cwd != preview.Token.Cwd || m.doc.Revision != preview.Token.Revision ||
		!reflect.DeepEqual(currentName, preview.Token.CurrentName) || strings.TrimSpace(m.doc.Metadata.Name) != "" || suggestedName(m.doc) != preview.Name {
		return false, nil
	}
	name := preview.Name
	if err := appendRecordExpected(SessionFilePath(m.Cwd, m.ID), m.Cwd, nil, nil, &MetadataUpdate{Name: &name}, preview.Token.Revision); err != nil {
		var conflict *ConflictError
		if errors.As(err, &conflict) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}
