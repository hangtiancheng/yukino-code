package workflow

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"sort"

	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
)

// SavedWorkflow is the persisted launch request of a run.
type SavedWorkflow struct {
	Source         string `json:"source"`
	StartedAt      int64  `json:"startedAt"`
	WorkflowName   string `json:"workflowName"`
	Args           any    `json:"args,omitempty"`
	MaxConcurrency *int   `json:"maxConcurrency,omitempty"`
}

// ParseSavedWorkflow validates a persisted request.
func ParseSavedWorkflow(raw map[string]any) (*SavedWorkflow, error) {
	name, ok := raw["workflowName"].(string)
	if !ok {
		return nil, errors.New("saved workflow requires a workflowName string")
	}
	source, ok := raw["source"].(string)
	if !ok || source == "" {
		return nil, errors.New("saved workflow requires source")
	}
	saved := &SavedWorkflow{WorkflowName: name, Source: source}
	if n, ok := raw["startedAt"].(float64); ok {
		saved.StartedAt = int64(n)
	}
	if value, ok := raw["args"]; ok {
		saved.Args = value
	}
	if value, ok := raw["maxConcurrency"]; ok && value != nil {
		number, err := toInt(value)
		if err != nil || number <= 0 {
			return nil, errors.New("saved workflow maxConcurrency must be a positive integer")
		}
		saved.MaxConcurrency = &number
	}
	return saved, nil
}

// WorkflowPersistence stores scripts under the
// project's workflows directory.
type WorkflowPersistence struct {
	Directory string
}

func NewWorkflowPersistence(cwd string) *WorkflowPersistence {
	directory, err := storage.ProjectPath(cwd, WorkflowRunsDir)
	if err != nil {
		directory = filepath.Join(cwd, ".yukino", WorkflowRunsDir)
	}
	// Go and TS journal formats differ even though both run QuickJS.
	return &WorkflowPersistence{Directory: filepath.Join(directory, "quickjs")}
}

func (p *WorkflowPersistence) Path(runID, filename string) (string, error) {
	if !RunIDRe.MatchString(runID) {
		return "", errors.New("Invalid workflow run ID")
	}
	return filepath.Join(p.Directory, runID, filename), nil
}

// SaveRequest writes the script and stores its request in SQLite, returning the script path.
func (p *WorkflowPersistence) SaveRequest(runID, script string, request *SavedWorkflow) (string, error) {
	scriptPath, err := p.Path(runID, ScriptFilename)
	if err != nil {
		return "", err
	}
	if err := storage.WriteFileAtomically(context.Background(), scriptPath, script); err != nil {
		return "", err
	}
	saved := *request
	saved.Source = script
	encoded, err := json.Marshal(saved)
	if err != nil {
		return "", err
	}
	err = storage.Write(func(tx *sql.Tx) error {
		_, err := tx.Exec("INSERT INTO workflow_metadata(directory,runId,request) VALUES(?,?,?) ON CONFLICT(directory,runId) DO UPDATE SET request=excluded.request", p.Directory, runID, string(encoded))
		return err
	})
	return scriptPath, err
}

func (p *WorkflowPersistence) ReadRequest(runID string) (*SavedWorkflow, error) {
	if !RunIDRe.MatchString(runID) {
		return nil, errors.New("invalid workflow run ID")
	}
	var raw []byte
	err := storage.Read(func(tx *sql.Tx) error {
		return tx.QueryRow("SELECT request FROM workflow_metadata WHERE directory=? AND runId=?", p.Directory, runID).Scan(&raw)
	})
	if err != nil {
		return nil, err
	}
	if raw == nil {
		return nil, sql.ErrNoRows
	}
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, err
	}
	return ParseSavedWorkflow(value)
}

func (p *WorkflowPersistence) WriteState(run *WorkflowRun) error {
	if !RunIDRe.MatchString(run.RunID) {
		return errors.New("invalid workflow run ID")
	}
	encoded, err := json.Marshal(run)
	if err != nil {
		return err
	}
	return storage.Write(func(tx *sql.Tx) error {
		_, err := tx.Exec("INSERT INTO workflow_metadata(directory,runId,state) VALUES(?,?,?) ON CONFLICT(directory,runId) DO UPDATE SET state=excluded.state", p.Directory, run.RunID, string(encoded))
		return err
	})
}

func (p *WorkflowPersistence) List() ([]*WorkflowRun, error) {
	var runs []*WorkflowRun
	err := storage.Read(func(tx *sql.Tx) error {
		return storage.Query(tx, "SELECT state FROM workflow_metadata WHERE directory=? AND state IS NOT NULL", func(rows *sql.Rows) error {
			var raw []byte
			if err := rows.Scan(&raw); err != nil {
				return err
			}
			run, err := parseWorkflowRun(raw)
			if err != nil {
				return nil
			}
			runs = append(runs, run)
			return nil
		}, p.Directory)
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(runs, func(i, j int) bool { return runs[i].StartedAt > runs[j].StartedAt })
	return runs, nil
}
