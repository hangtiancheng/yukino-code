package todo

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"

	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
)

var listIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

type Snapshot struct {
	NextID int     `json:"nextId"`
	Tasks  []*Task `json:"tasks"`
}
type Store struct {
	id      string
	boardID string
}

func NewStore(listID string) (*Store, error) {
	if !listIDPattern.MatchString(listID) {
		return nil, errors.New("Invalid task list ID")
	}
	return &Store{id: listID, boardID: "private:" + listID}, nil
}
func (s *Store) BoardID() string { return s.boardID }
func LoadSnapshot(tx *sql.Tx, id string, shared bool) (Snapshot, error) {
	query := "SELECT payload FROM task_board WHERE sessionId=?"
	if shared {
		query = "SELECT payload FROM shared_task_board WHERE team=?"
	}
	var data []byte
	err := tx.QueryRow(query, id).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return Snapshot{NextID: 1, Tasks: []*Task{}}, nil
	}
	if err != nil {
		return Snapshot{}, err
	}
	var raw struct {
		NextID json.RawMessage  `json:"nextId"`
		Tasks  []map[string]any `json:"tasks"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return Snapshot{}, err
	}
	var nextID int
	if err := json.Unmarshal(raw.NextID, &nextID); err != nil || nextID < 1 || float64(nextID) > 9007199254740991 {
		return Snapshot{}, errors.New("Invalid task ID counter")
	}
	if raw.Tasks == nil {
		return Snapshot{}, errors.New("Invalid task snapshot")
	}
	tasks := make([]*Task, 0, len(raw.Tasks))
	for _, fields := range raw.Tasks {
		for _, key := range []string{"id", "subject", "description", "status", "blocks", "blockedBy", "metadata"} {
			if fields[key] == nil {
				return Snapshot{}, fmt.Errorf("Invalid task field: %s", key)
			}
		}
		if shared {
			if _, ok := fields["createdBy"].(string); !ok {
				return Snapshot{}, errors.New("Invalid createdBy")
			}
		}
		for _, key := range []string{"owner", "priority"} {
			if value, exists := fields[key]; exists && value == nil {
				return Snapshot{}, fmt.Errorf("Invalid task field: %s", key)
			}
		}
		if value, exists := fields["priority"]; exists {
			priority, ok := value.(string)
			if !ok || !slices.Contains([]string{"high", "medium", "low"}, priority) {
				return Snapshot{}, errors.New("Invalid task priority")
			}
		}
		if !shared {
			delete(fields, "createdBy")
		}
		task := &Task{}
		if err := assignTaskFields(task, fields); err != nil {
			return Snapshot{}, err
		}
		task.ID, _ = fields["id"].(string)
		if !taskIDPattern.MatchString(task.ID) {
			return Snapshot{}, errors.New("Invalid task ID")
		}
		if !shared {
			task.CreatedBy = nil
		}
		if err := validateTask(task); err != nil {
			return Snapshot{}, err
		}
		tasks = append(tasks, task)
		if taskIDNumber(task.ID) >= float64(nextID) {
			// The shared board reports its own counter error text, mirroring
			// SHARED_TASK_INVALID_ID_COUNTER_ERROR in teams/shared-task.ts.
			if shared {
				return Snapshot{}, errors.New("Invalid shared task ID counter")
			}
			return Snapshot{}, errors.New("Invalid task ID counter")
		}
	}
	return Snapshot{NextID: nextID, Tasks: tasks}, ValidateDependencies(tasks)
}
func (s *Store) Load() (Snapshot, error) {
	result := Snapshot{NextID: 1, Tasks: []*Task{}}
	err := storage.Read(func(tx *sql.Tx) error {
		var err error
		result, err = LoadSnapshot(tx, s.id, false)
		return err
	})
	if err != nil {
		return Snapshot{}, fmt.Errorf("Cannot load an unreadable task list: %w", err)
	}
	return result, nil
}
func SaveSnapshot(tx *sql.Tx, id string, shared bool, snapshot Snapshot) error {
	if err := ValidateDependencies(snapshot.Tasks); err != nil {
		return err
	}
	data, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	query := "INSERT INTO task_board(sessionId,payload) VALUES(?,?) ON CONFLICT(sessionId) DO UPDATE SET payload=excluded.payload"
	if shared {
		query = "INSERT INTO shared_task_board(team,payload) VALUES(?,?) ON CONFLICT(team) DO UPDATE SET payload=excluded.payload"
	}
	_, err = tx.Exec(query, id, string(data))
	return err
}
func (s *Store) update(apply func(Snapshot) (Snapshot, error)) (Snapshot, error) {
	var result Snapshot
	err := storage.Write(func(tx *sql.Tx) error {
		snapshot, err := LoadSnapshot(tx, s.id, false)
		if err != nil {
			return err
		}
		result, err = apply(snapshot)
		if err != nil {
			return err
		}
		return SaveSnapshot(tx, s.id, false, result)
	})
	return result, err
}
