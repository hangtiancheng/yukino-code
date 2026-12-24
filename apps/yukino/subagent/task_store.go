package subagent

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

type storedBackgroundTask struct {
	tools.BackgroundTask
	Notified bool `json:"notified"`
}
type backgroundTaskStore struct{ sessionID string }

var backgroundTaskIDPattern = regexp.MustCompile(`^[\w-]+-[1-9]\d*$`)

func newBackgroundTaskStore(sessionID string) (*backgroundTaskStore, error) {
	_, err := storage.SessionPath(sessionID)
	if err != nil {
		return nil, err
	}
	return &backgroundTaskStore{sessionID}, nil
}
func validateTaskRecord(data []byte) (storedBackgroundTask, error) {
	var record storedBackgroundTask
	if err := json.Unmarshal(data, &record); err != nil {
		return record, err
	}
	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		return record, err
	}
	for _, key := range []string{"id", "name", "status", "output"} {
		if _, ok := decoded[key].(string); !ok {
			return record, fmt.Errorf("Invalid background task record: %s must be a string", key)
		}
	}
	if _, ok := decoded["startedAt"].(float64); !ok {
		return record, fmt.Errorf("Invalid background task record: startedAt must be a number")
	}
	if _, ok := decoded["notified"].(bool); !ok {
		return record, fmt.Errorf("Invalid background task record: notified must be a boolean")
	}
	for _, key := range []string{"kind", "originToolCallId", "error", "transcriptId"} {
		if value, exists := decoded[key]; exists {
			if _, ok := value.(string); !ok {
				return record, fmt.Errorf("Invalid background task record: %s must be a string", key)
			}
		}
	}
	if !backgroundTaskIDPattern.MatchString(record.ID) || record.Status != "running" && record.Status != "completed" && record.Status != "failed" && record.Status != "cancelled" || record.Kind != "" && record.Kind != "agent" && record.Kind != "shell" && record.Kind != "workflow" {
		return record, fmt.Errorf("Invalid background task record")
	}
	return record, nil
}
func (s *backgroundTaskStore) get(id string) (*storedBackgroundTask, error) {
	if !backgroundTaskIDPattern.MatchString(id) {
		return nil, nil
	}
	records, err := s.query(id)
	if len(records) == 0 || err != nil {
		return nil, err
	}
	return &records[0], nil
}
func (s *backgroundTaskStore) query(id string) ([]storedBackgroundTask, error) {
	var out []storedBackgroundTask
	query := "SELECT id,payload FROM background_tasks WHERE sessionId=?"
	args := []any{s.sessionID}
	if id != "" {
		query += " AND id=?"
		args = append(args, id)
	}
	err := storage.Read(func(tx *sql.Tx) error {
		return storage.Query(tx, query, func(rows *sql.Rows) error {
			var key string
			var data []byte
			if err := rows.Scan(&key, &data); err != nil {
				return err
			}
			r, err := validateTaskRecord(data)
			if err != nil {
				return err
			}
			if key != r.ID {
				return fmt.Errorf("background task ID mismatch: %s", key)
			}
			out = append(out, r)
			return nil
		}, args...)
	})
	return out, err
}
func (s *backgroundTaskStore) load() ([]storedBackgroundTask, error) {
	out, err := s.query("")
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].StartedAt != out[j].StartedAt {
			return out[i].StartedAt < out[j].StartedAt
		}
		return taskIDNumber(out[i].ID) < taskIDNumber(out[j].ID)
	})
	return out, nil
}
func taskIDNumber(id string) uint64 {
	parts := strings.Split(id, "-")
	n, _ := strconv.ParseUint(parts[len(parts)-1], 10, 64)
	return n
}
func (s *backgroundTaskStore) save(record storedBackgroundTask) error {
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}
	if _, err := validateTaskRecord(data); err != nil {
		return err
	}
	return storage.Write(func(tx *sql.Tx) error {
		_, err := tx.Exec("INSERT INTO background_tasks(sessionId,id,payload) VALUES(?,?,?) ON CONFLICT(sessionId,id) DO UPDATE SET payload=excluded.payload", s.sessionID, record.ID, string(data))
		return err
	})
}
