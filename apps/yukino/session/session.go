package session

import (
	"cmp"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/history"
	"github.com/hangtiancheng/yukino-code/apps/yukino/internal/parallel"
	"github.com/hangtiancheng/yukino-code/apps/yukino/logger"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

// log mirrors the reference's createChildLogger({ module: "session" }).
var log = logger.CreateChildLogger("session")

const (
	CodeModeRecord      = "code-mode"
	CodeModeRecovery    = "code-mode-recovery"
	TypeCompactBoundary = "compact_boundary"
	// GoalRecord marks goal-state lines, which are not conversation messages.
	GoalRecord = "goal_state"

	FirstMessagePreviewChars = 100
)

type CompactBoundary struct {
	Details *conversation.FileOperations `json:"details,omitempty"`
	Summary string                       `json:"summary"`
	Keep    []KeepMessage                `json:"keep"`
}

// SaveCompactBoundary appends a compaction boundary to the session transcript,
// mirroring saveCompactBoundary in the reference.
func SaveCompactBoundary(workDir, sessionID string, boundary CompactBoundary) error {
	if err := history.RegisterProject(workDir); err != nil {
		return err
	}
	path := SessionFilePath(workDir, sessionID)
	if path == "" {
		return errors.New(storage.InvalidSessionIDError)
	}
	return SaveTranscriptCompactBoundary(path, boundary)
}

// SaveTranscriptCompactBoundary appends a compaction boundary to a specific
// transcript path, mirroring saveTranscriptCompactBoundary in the reference.
// The summary and the verbatim kept tail are inlined into one COMPACT_BOUNDARY
// record. Pre-boundary messages remain in the session tree but
// are not replayed on resume (see RebuildFromSession).
func SaveTranscriptCompactBoundary(filePath string, boundary CompactBoundary) error {
	if boundary.Keep == nil {
		boundary.Keep = []KeepMessage{}
	}
	blob, err := json.Marshal(boundary)
	if err != nil {
		return err
	}
	return SaveTranscriptMessage(filePath, Message{
		Role:      "system",
		Type:      TypeCompactBoundary,
		Content:   string(blob),
		Timestamp: Now(),
	})
}

func FindLastCompactBoundary(msgs []Message) (boundary CompactBoundary, after []Message, ok bool) {
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Type != TypeCompactBoundary {
			continue
		}
		var raw map[string]json.RawMessage
		if json.Unmarshal([]byte(msgs[i].Content), &raw) != nil || raw["summary"] == nil || raw["keep"] == nil {
			continue
		}
		var candidate CompactBoundary
		if json.Unmarshal([]byte(msgs[i].Content), &candidate) != nil || strings.TrimSpace(candidate.Summary) == "" || candidate.Keep == nil {
			continue
		}
		for _, message := range msgs[i+1:] {
			if message.Type != TypeCompactBoundary {
				after = append(after, message)
			}
		}
		return candidate, after, true
	}
	return CompactBoundary{}, nil, false
}

func RebuildFromSession(saved []Message, includeExcludedUserBash bool) ([]conversation.Message, error) {
	boundary, after, compacted := FindLastCompactBoundary(saved)
	var messages []Message
	if compacted {
		summary := fmt.Sprintf("The conversation history before this point was compacted into the following summary:\n\n<summary>\n%s\n</summary>", boundary.Summary)
		if len(boundary.Keep) > 0 {
			summary += "\n\nRecent messages have been preserved verbatim."
		}
		messages = append(messages, Message{Role: "user", Content: summary, FileOperations: boundary.Details})
		for _, kept := range boundary.Keep {
			messages = append(messages, Message(kept))
		}
		messages = append(messages, after...)
	} else {
		messages = saved
	}
	restored := make([]conversation.Message, 0, len(messages))
	var recoveries []conversation.ToolResultBlock
	for _, message := range messages {
		if message.Type == TypeBranchSummary && message.Role == "system" {
			if reminder, details := branchReminder(message.Content); reminder != "" {
				restored = append(restored, conversation.Message{Role: "user", Content: reminder, FileOperations: details})
			}
			continue
		}
		if message.Type == CodeModeRecovery {
			result, err := recoveredResult(message)
			if err != nil {
				return nil, err
			}
			recoveries = append(recoveries, result)
			continue
		}
		if message.Type == TypeCompactBoundary || message.Role != "user" && message.Role != "assistant" || message.Empty() {
			continue
		}
		if message.UserBash != nil && message.UserBash.ExcludeFromContext && !includeExcludedUserBash {
			continue
		}
		restored = append(restored, message.ToConversation())
	}
	if len(recoveries) == 0 {
		return restored, nil
	}
	calls := map[string]int{}
	completed := map[string]bool{}
	for i, m := range restored {
		for _, call := range m.ToolUses {
			if _, ok := calls[call.ToolUseID]; !ok {
				calls[call.ToolUseID] = i
			}
		}
		for _, result := range m.ToolResults {
			completed[result.ToolUseID] = true
		}
	}
	inserts := map[int][]conversation.ToolResultBlock{}
	for _, result := range recoveries {
		id := result.ToolUseID
		if completed[id] {
			continue
		}
		i, ok := calls[id]
		if !ok {
			return nil, fmt.Errorf("%w: orphaned recovery", invalidRecord)
		}
		completed[id] = true
		if i+1 < len(restored) && len(restored[i+1].ToolResults) > 0 {
			restored[i+1].ToolResults = append(restored[i+1].ToolResults, result)
		} else {
			inserts[i] = append(inserts[i], result)
		}
	}
	if len(inserts) == 0 {
		return restored, nil
	}
	out := make([]conversation.Message, 0, len(restored)+len(inserts))
	for i, msg := range restored {
		out = append(out, msg)
		if results := inserts[i]; len(results) > 0 {
			out = append(out, conversation.Message{Role: "user", ToolResults: results})
		}
	}
	return out, nil
}

type SessionInfo struct {
	Metadata
	Error        string
	ID           string
	FirstMessage string
	MessageCount int
	FileSize     int64
	ModTime      time.Time
	// LastUserMessageTime is the newest user input timestamp; nil when the
	// session holds no user messages.
	LastUserMessageTime *time.Time
}

// ProjectSessionInfo is a SessionInfo annotated with its owning project, as
// returned by ListAllSessions.
type ProjectSessionInfo struct {
	SessionInfo
	Cwd        string
	ProjectKey string
}

func NewID() string {
	timestamp := strconv.FormatInt(time.Now().UnixMilli(), 36)
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}
	return timestamp + "-" + hex.EncodeToString(buf)
}

func SessionFilePath(workDir, id string) string {
	if !storage.SessionIDRe.MatchString(id) {
		return ""
	}
	dir, err := storage.GetSessionsDir(workDir)
	if err != nil {
		return ""
	}
	return filepath.Join(dir, id)
}

func SaveMessage(workDir, sessionID string, msg Message) error {
	return appendRecord(SessionFilePath(workDir, sessionID), workDir, []Message{msg}, nil, nil)
}

func SaveUserMessage(workDir, sessionID string, input history.InputEntry, message Message) (Message, error) {
	return SavePrompt(nil, workDir, sessionID, input, message)
}

func SavePrompt(conv *conversation.Manager, workDir, sessionID string, input history.InputEntry, message Message) (Message, error) {
	canonical, err := utils.CanonicalPath(workDir, 0)
	if err != nil {
		return Message{}, err
	}
	if input.Cwd != canonical || input.SessionID == nil || *input.SessionID != sessionID {
		return Message{}, errors.New("User input does not belong to this project and session.")
	}
	message.Role = "user"
	message.Timestamp = float64(input.Timestamp) / 1000
	if message.UserBash == nil {
		message.UserInput = &conversation.UserInput{ID: input.ID, Timestamp: input.Timestamp}
	}
	if conv != nil && message.UserInput != nil && len(conv.PendingToolUses("CodeMode")) != 0 {
		conv.DeferPrompt(message.ToConversation())
		return message, nil
	}
	return message, SaveMessage(workDir, sessionID, message)
}

func SaveTranscriptMessage(path string, messages ...Message) error {
	if len(messages) == 0 {
		return nil
	}
	return appendRecord(path, "", messages, nil, nil)
}

func LoadSession(workDir, sessionID string) ([]Message, error) {
	return LoadTranscript(SessionFilePath(workDir, sessionID))
}

type summaryKey struct {
	key, generation string
	revision        int
}

var summaryCache = struct {
	sync.Mutex
	values map[summaryKey]SessionInfo
}{values: map[summaryKey]SessionInfo{}}

func (s SessionInfo) clone() SessionInfo {
	s.Tags = slices.Clone(s.Tags)
	if s.LastUserMessageTime != nil {
		t := *s.LastUserMessageTime
		s.LastUserMessageTime = &t
	}
	return s
}

func sessionIndex(workDir string) ([]summaryKey, []SessionInfo) {
	dir, err := storage.GetSessionsDir(workDir)
	if err != nil {
		return nil, nil
	}
	dir, err = utils.CanonicalPath(dir, 0)
	if err != nil {
		return nil, nil
	}
	var keys []summaryKey
	var sessions []SessionInfo
	err = storage.Read(func(tx *sql.Tx) error {
		return storage.Query(tx, "SELECT key,generation,revision,sessionId,size,modifiedAt FROM sessions WHERE directory=?", func(rows *sql.Rows) error {
			var k summaryKey
			var info SessionInfo
			var modified int64
			if err := rows.Scan(&k.key, &k.generation, &k.revision, &info.ID, &info.FileSize, &modified); err != nil {
				return err
			}
			info.ModTime = time.UnixMilli(modified)
			keys = append(keys, k)
			sessions = append(sessions, info)
			return nil
		}, dir)
	})
	if err != nil {
		log.Error(map[string]any{"err": err}, "session list failed")
		return nil, nil
	}
	return keys, sessions
}

func fillSummaries(keys []summaryKey, sessions []SessionInfo) {
	var missing []int
	summaryCache.Lock()
	for i, k := range keys {
		if cached, ok := summaryCache.values[k]; ok {
			sessions[i] = cached.clone()
		} else {
			missing = append(missing, i)
		}
	}
	summaryCache.Unlock()
	parallel.For(len(missing), func(index int) {
		i := missing[index]
		k := keys[i]
		info := &sessions[i]
		var doc *document
		err := storage.Read(func(tx *sql.Tx) error { var err error; doc, err = readDocument(tx, k.key); return err })
		if err != nil || doc == nil {
			info.Error = "Invalid session record"
			return
		}
		info.Metadata = doc.metadata
		for _, id := range doc.path {
			msg := doc.entries[id].Message
			if msg.Type != "" {
				continue
			}
			info.MessageCount++
			if msg.Role != "user" || len(msg.ToolResults) > 0 {
				continue
			}
			if info.FirstMessage == "" {
				info.FirstMessage = strings.Clone(utils.TruncateUTF16(msg.ToConversation().ContentText(), FirstMessagePreviewChars))
			}
			if msg.UserInput != nil && (info.LastUserMessageTime == nil || msg.UserInput.Timestamp > info.LastUserMessageTime.UnixMilli()) {
				t := time.UnixMilli(msg.UserInput.Timestamp)
				info.LastUserMessageTime = &t
			}
		}
		if doc.revision == k.revision && doc.generation == k.generation {
			summaryCache.Lock()
			if len(summaryCache.values) >= 4096 {
				clear(summaryCache.values)
			}
			summaryCache.values[k] = info.clone()
			summaryCache.Unlock()
		}
	})
}

func (s SessionInfo) ActivityMillis() int64 {
	if s.LastUserMessageTime == nil {
		return -1
	}
	return s.LastUserMessageTime.UnixMilli()
}

func compareSessions(a, b SessionInfo) int {
	return cmp.Or(cmp.Compare(b.ActivityMillis(), a.ActivityMillis()), strings.Compare(a.ID, b.ID))
}

func ListSessions(workDir string) []SessionInfo {
	keys, rows := sessionIndex(workDir)
	fillSummaries(keys, rows)
	slices.SortFunc(rows, compareSessions)
	return rows
}

func ListAllSessions() []ProjectSessionInfo {
	projects, err := history.ListProjects()
	if err != nil {
		return nil
	}
	type index struct {
		keys []summaryKey
		rows []SessionInfo
	}
	indices := make([]index, len(projects))
	parallel.For(len(projects), func(i int) {
		indices[i].keys, indices[i].rows = sessionIndex(projects[i].Cwd)
	})
	count := 0
	for _, idx := range indices {
		count += len(idx.keys)
	}
	if count == 0 {
		return nil
	}
	// Flatten first so projects share one bounded pool of transcript readers.
	keys := make([]summaryKey, 0, count)
	rows := make([]SessionInfo, 0, count)
	for _, idx := range indices {
		keys = append(keys, idx.keys...)
		rows = append(rows, idx.rows...)
	}
	fillSummaries(keys, rows)
	sessions := make([]ProjectSessionInfo, count)
	n := 0
	for i, idx := range indices {
		for range idx.keys {
			sessions[n] = ProjectSessionInfo{SessionInfo: rows[n], Cwd: projects[i].Cwd, ProjectKey: projects[i].ProjectKey}
			n++
		}
	}
	slices.SortFunc(sessions, func(a, b ProjectSessionInfo) int {
		return cmp.Or(compareSessions(a.SessionInfo, b.SessionInfo), strings.Compare(a.ProjectKey, b.ProjectKey))
	})
	return sessions
}

func FlushPrompts(path string, conv *conversation.Manager) error {
	prompts := conv.DeferredPrompts()
	if len(prompts) == 0 {
		return nil
	}
	records := make([]Message, len(prompts))
	for i, msg := range prompts {
		records[i] = FromConversation(msg)
		records[i].Timestamp = float64(msg.UserInput.Timestamp) / 1000
	}
	if err := SaveTranscriptMessage(path, records...); err != nil {
		return err
	}
	conv.ClearDeferredPrompts()
	return nil
}
