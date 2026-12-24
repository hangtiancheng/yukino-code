package session

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

type ToolDeclaration struct {
	Name              string `json:"name"`
	SchemaFingerprint string `json:"schemaFingerprint"`
	SourceFingerprint string `json:"sourceFingerprint"`
}

const MaxToolDeclarations = 1024

var fingerprintPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)
var unsafeToolIdentifier = regexp.MustCompile(`(?i)\p{Cc}|//|\bBearer\s+|\b(?:sk|sess|gh[pousr]|github_pat|xox[baprs])[_-]|\bAKIA[A-Z\d]{16}\b|\beyJ[A-Za-z\d_-]+\.`)

func runtimeIdentifier(s string) bool {
	return utf8.ValidString(s) && strings.TrimSpace(s) != "" && utils.UTF16Len(s) <= 256 && s != "__proto__" && s != "constructor" && s != "prototype" && !unsafeToolIdentifier.MatchString(s)
}

func (d ToolDeclaration) Valid() bool {
	return runtimeIdentifier(d.Name) && fingerprintPattern.MatchString(d.SchemaFingerprint) && fingerprintPattern.MatchString(d.SourceFingerprint)
}

type ProviderTarget struct {
	Name                string `json:"name"`
	Protocol            string `json:"protocol"`
	Model               string `json:"model"`
	EndpointFingerprint string `json:"endpointFingerprint"`
}

type RuntimeState struct {
	Provider   ProviderTarget    `json:"provider"`
	Thinking   string            `json:"thinking"`
	Tools      []ToolDeclaration `json:"tools"`
	Discovered []string          `json:"discovered"`
}

func (state RuntimeState) Valid() bool {
	p := state.Provider
	if !runtimeIdentifier(p.Name) || !runtimeIdentifier(p.Model) || !fingerprintPattern.MatchString(p.EndpointFingerprint) ||
		(p.Protocol != "anthropic" && p.Protocol != "openai" && p.Protocol != "openai-compat") || !config.IsValidThinkingLevel(state.Thinking) ||
		state.Tools == nil || state.Discovered == nil || len(state.Tools) > MaxToolDeclarations || len(state.Discovered) > len(state.Tools) {
		return false
	}
	names := make(map[string]bool, len(state.Tools))
	for _, tool := range state.Tools {
		if names[tool.Name] || !tool.Valid() {
			return false
		}
		names[tool.Name] = true
	}
	for _, name := range state.Discovered {
		if !names[name] {
			return false
		}
		delete(names, name)
	}
	return true
}

func decodeRuntimeState(value any) (*RuntimeState, error) {
	root, ok := value.(map[string]any)
	if !ok || len(root) != 4 {
		return nil, invalidRecord
	}
	provider, _ := root["provider"].(map[string]any)
	tools, _ := root["tools"].([]any)
	if len(provider) != 4 || len(tools) > MaxToolDeclarations {
		return nil, invalidRecord
	}
	for _, tool := range tools {
		entry, _ := tool.(map[string]any)
		if len(entry) != 3 {
			return nil, invalidRecord
		}
	}
	data, err := json.Marshal(value)
	if err != nil {
		return nil, invalidRecord
	}
	var state RuntimeState
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&state) != nil || !state.Valid() {
		return nil, invalidRecord
	}
	return &state, nil
}

func LatestRuntimeState(messages []Message) *RuntimeState {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].State != nil {
			return messages[i].State
		}
	}
	return nil
}

func Fingerprint(value any) string {
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	if encoder.Encode(value) != nil {
		return ""
	}
	digest := sha256.Sum256(bytes.TrimSuffix(buf.Bytes(), []byte{'\n'}))
	return hex.EncodeToString(digest[:])
}

func LatestEntryState(entries []Entry) *RuntimeState {
	for i := len(entries) - 1; i >= 0; i-- {
		if state := entries[i].Message.State; state != nil {
			return state
		}
	}
	return nil
}
