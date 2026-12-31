package workflow

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"

	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
)

// AgentCallKey hashes the replay identity of an agent call: the prompt plus
// the canonical JSON of the params without label/phase.
func AgentCallKey(prompt string, params *AgentRunParams) string {
	rest := map[string]any{"prompt": params.Prompt}
	if params.Schema != nil {
		rest["schema"] = params.Schema
	}
	if params.Model != "" {
		rest["model"] = params.Model
	}
	if params.MaxTokens != 0 {
		rest["maxTokens"] = params.MaxTokens
	}
	if params.AgentType != "" {
		rest["agentType"] = params.AgentType
	}
	if params.Isolation != "" {
		rest["isolation"] = params.Isolation
	}
	if params.AllowedTools != nil {
		rest["allowedTools"] = params.AllowedTools
	}
	encoded, err := json.Marshal(rest)
	if err != nil {
		encoded = []byte("{}")
	}
	sum := sha256.Sum256(append([]byte(prompt+"\n"), encoded...))
	return hex.EncodeToString(sum[:])
}

// JournalStore persists per-run agent call journals.
type JournalStore interface {
	Read(runID string) ([]JournalEntry, error)
	Start(runID string, seq int, key string) error
	Append(runID string, entry JournalEntry) error
	Replace(runID string, entries []JournalEntry) error
}

const maxJournalBytes = 32 << 20

type sqliteJournal struct{ directory string }

func NewJournalStore(dir string) JournalStore { return sqliteJournal{dir} }

func (s sqliteJournal) Read(id string) ([]JournalEntry, error) {
	if !RunIDRe.MatchString(id) {
		return nil, errors.New("invalid workflow run ID")
	}
	remaining := maxJournalBytes
	var entries []JournalEntry
	err := storage.Read(func(tx *sql.Tx) error {
		return storage.Query(tx, "SELECT seq,CASE WHEN octet_length(payload)<? THEN payload END FROM workflow_journal WHERE directory=? AND runId=? ORDER BY seq", func(rows *sql.Rows) error {
			var raw []byte
			var seq int
			if err := rows.Scan(&seq, &raw); err != nil {
				return err
			}
			remaining -= len(raw) + 1
			if raw == nil || remaining < 0 || seq < 0 || seq >= MaxTotalAgents {
				return errors.New("invalid or oversized Workflow journal")
			}
			var value map[string]any
			if err := json.Unmarshal(raw, &value); err != nil {
				return err
			}
			if value["kind"] == "started" {
				return errors.New("Workflow cannot resume: agent started without a recorded outcome; unknown side effects will not be retried")
			}
			e, err := ParseJournalEntry(value)
			if err != nil {
				return err
			}
			if e.Seq != seq {
				return errors.New("invalid Workflow journal sequence")
			}
			entries = append(entries, *e)
			return nil
		}, maxJournalBytes, s.directory, id)
	})
	return entries, err
}
func (s sqliteJournal) Start(id string, seq int, key string) error {
	if !RunIDRe.MatchString(id) || seq < 0 || seq >= MaxTotalAgents {
		return errors.New("invalid workflow agent call")
	}
	raw, err := json.Marshal(map[string]any{"kind": "started", "key": key, "seq": seq})
	if err != nil {
		return err
	}
	return storage.Write(func(tx *sql.Tx) error {
		_, err := tx.Exec("INSERT INTO workflow_journal(directory,runId,seq,payload) VALUES(?,?,?,?)", s.directory, id, seq, string(raw))
		return err
	})
}

func (s sqliteJournal) Append(id string, e JournalEntry) error {
	return s.write(id, []JournalEntry{e}, false)
}
func (s sqliteJournal) Replace(id string, entries []JournalEntry) error {
	return s.write(id, entries, true)
}
func (s sqliteJournal) write(id string, entries []JournalEntry, replace bool) error {
	if !RunIDRe.MatchString(id) {
		return errors.New("invalid workflow run ID")
	}
	return storage.Write(func(tx *sql.Tx) error {
		if replace {
			if _, err := tx.Exec("DELETE FROM workflow_journal WHERE directory=? AND runId=?", s.directory, id); err != nil {
				return err
			}
		}
		stmt, err := tx.Prepare(`INSERT INTO workflow_journal(directory,runId,seq,payload) VALUES(?,?,?,?)
 ON CONFLICT(directory,runId,seq) DO UPDATE SET payload=excluded.payload
 WHERE json_extract(workflow_journal.payload,'$.kind')='started'
 AND json_extract(workflow_journal.payload,'$.key')=json_extract(excluded.payload,'$.key')`)
		if err != nil {
			return err
		}
		defer stmt.Close()
		for _, e := range entries {
			raw, err := json.Marshal(e)
			if err != nil {
				return err
			}
			if len(raw) >= maxJournalBytes || e.Seq < 0 || e.Seq >= MaxTotalAgents {
				return errors.New("invalid or oversized Workflow journal")
			}
			res, err := stmt.Exec(s.directory, id, e.Seq, string(raw))
			if err != nil {
				return err
			}
			if n, err := res.RowsAffected(); err != nil || n != 1 {
				return errors.New("conflicting Workflow journal outcome")
			}
		}
		return nil
	})
}
