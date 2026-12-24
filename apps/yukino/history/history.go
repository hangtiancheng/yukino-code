package history

import (
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"time"

	"github.com/google/uuid"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

const MaxHistoryEntries = 10_000

var (
	projectKeyRe = regexp.MustCompile(`^[a-f0-9]{64}$`)
	sessionIDRe  = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
)

var validSources = map[string]bool{"cli": true, "ws": true, "print": true, "sdk": true, "rpc": true, "acp": true}

type ProjectInfo struct {
	ProjectKey string `json:"projectKey"`
	Cwd        string `json:"cwd"`
	CreatedAt  int64  `json:"createdAt"`
}

type InputEntry struct {
	Type        string  `json:"type"`
	ID          string  `json:"id"`
	Timestamp   int64   `json:"timestamp"`
	Cwd         string  `json:"cwd"`
	SessionID   *string `json:"sessionId"`
	Source      string  `json:"source"`
	Text        string  `json:"text"`
	CommandName *string `json:"commandName"`
}

type InputOptions struct {
	Cwd         string
	SessionID   *string
	Source      string
	Text        string
	CommandName *string
}

type CommandUsage struct {
	UsageCount int   `json:"usageCount"`
	LastUsedAt int64 `json:"lastUsedAt"`
}

var inputIDPattern = regexp.MustCompile(`(?i)^(?:[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}|00000000-0000-0000-0000-000000000000|ffffffff-ffff-ffff-ffff-ffffffffffff)$`)

func validateInput(record InputEntry) error {
	if !inputIDPattern.MatchString(record.ID) {
		return errors.New("invalid input id")
	}
	if record.Timestamp < 0 || record.Timestamp > 9007199254740991 {
		return errors.New("negative timestamp")
	}
	if !filepath.IsAbs(record.Cwd) {
		return errors.New("cwd must be absolute")
	}
	if record.SessionID != nil && !sessionIDRe.MatchString(*record.SessionID) {
		return errors.New("invalid sessionId")
	}
	if !validSources[record.Source] {
		return fmt.Errorf("invalid source %q", record.Source)
	}
	if record.Type != "input" {
		return errors.New("invalid input type")
	}
	if record.Text == "" {
		return errors.New("text must not be empty")
	}
	if record.CommandName != nil && *record.CommandName == "" {
		return errors.New("commandName must not be empty")
	}
	return nil
}

func InsertProject(tx *sql.Tx, cwd string) error {
	key, err := storage.ProjectKey(cwd)
	if err != nil {
		return err
	}
	_, err = tx.Exec("INSERT INTO projects(projectKey,cwd,createdAt) VALUES(?,?,?) ON CONFLICT(projectKey) DO NOTHING", key, cwd, time.Now().UnixMilli())
	return err
}
func RegisterProject(cwd string) error {
	canonical, err := utils.CanonicalPath(cwd, 0)
	if err != nil {
		return err
	}
	return storage.Write(func(tx *sql.Tx) error { return InsertProject(tx, canonical) })
}
func RecordInput(options InputOptions) (InputEntry, error) {
	canonical, err := utils.CanonicalPath(options.Cwd, 0)
	if err != nil {
		return InputEntry{}, err
	}
	if options.SessionID != nil {
		value := *options.SessionID
		options.SessionID = &value
	}
	if options.CommandName != nil {
		value := *options.CommandName
		options.CommandName = &value
	}
	entry := InputEntry{
		Type:        "input",
		ID:          uuid.NewString(),
		Timestamp:   time.Now().UnixMilli(),
		Cwd:         canonical,
		SessionID:   options.SessionID,
		Source:      options.Source,
		Text:        options.Text,
		CommandName: options.CommandName,
	}
	if err := validateInput(entry); err != nil {
		return InputEntry{}, err
	}

	err = storage.Write(func(tx *sql.Tx) error {
		if err := InsertProject(tx, canonical); err != nil {
			return err
		}
		result, err := tx.Exec("INSERT INTO inputs(id,timestamp,cwd,sessionId,source,text,commandName) VALUES(?,?,?,?,?,json_quote(?),nullif(json_quote(?),'null'))", entry.ID, entry.Timestamp, canonical, entry.SessionID, entry.Source, entry.Text, entry.CommandName)
		if err != nil {
			return err
		}
		seq, err := result.LastInsertId()
		if err != nil {
			return err
		}
		if seq > MaxHistoryEntries {
			if _, err = tx.Exec("DELETE FROM inputs WHERE seq<=?", seq-MaxHistoryEntries); err != nil {
				return err
			}
		}
		if entry.CommandName != nil {
			_, err = tx.Exec("INSERT INTO command_usage(name,usageCount,lastUsedAt) VALUES(json_quote(?),1,?) ON CONFLICT(name) DO UPDATE SET usageCount=usageCount+1,lastUsedAt=max(lastUsedAt,excluded.lastUsedAt)", *entry.CommandName, entry.Timestamp)
		}
		return err
	})
	return entry, err
}
func LoadInputs() ([]InputEntry, error) {
	var entries []InputEntry
	err := storage.Read(func(tx *sql.Tx) error {
		return storage.Query(tx, "SELECT id,timestamp,cwd,sessionId,source,json_extract(text,'$'),json_extract(commandName,'$') FROM inputs ORDER BY seq", func(rows *sql.Rows) error {
			e := InputEntry{Type: "input"}
			if err := rows.Scan(&e.ID, &e.Timestamp, &e.Cwd, &e.SessionID, &e.Source, &e.Text, &e.CommandName); err != nil {
				return err
			}
			if err := validateInput(e); err != nil {
				return err
			}
			entries = append(entries, e)
			return nil
		})
	})
	return entries, err
}
func LoadInputTexts() ([]string, error) {
	inputs, err := LoadInputs()
	if err != nil {
		return nil, err
	}
	texts := []string{}
	for _, input := range inputs {
		if len(texts) == 0 || texts[len(texts)-1] != input.Text {
			texts = append(texts, input.Text)
		}
	}
	return texts, nil
}

func GetCommandUsage() (CommandUsageSnapshot, error) {
	usage := CommandUsageSnapshot{Entries: map[string]CommandUsage{}}
	err := storage.Read(func(tx *sql.Tx) error {
		return storage.Query(tx, "SELECT json_extract(name,'$'),usageCount,lastUsedAt FROM command_usage ORDER BY rowid", func(rows *sql.Rows) error {
			var name string
			var u CommandUsage
			if err := rows.Scan(&name, &u.UsageCount, &u.LastUsedAt); err != nil {
				return err
			}
			if u.UsageCount < 0 || u.LastUsedAt < 0 {
				return errors.New("invalid command usage")
			}
			usage.Entries[name] = u
			usage.Order = append(usage.Order, name)
			return nil
		})
	})
	usage.Order = jsObjectOrder(usage.Order)
	return usage, err
}
func ListProjects() ([]ProjectInfo, error) {
	var projects []ProjectInfo
	err := storage.Read(func(tx *sql.Tx) error {
		return storage.Query(tx, "SELECT projectKey,cwd,createdAt FROM projects ORDER BY projectKey", func(rows *sql.Rows) error {
			var p ProjectInfo
			if err := rows.Scan(&p.ProjectKey, &p.Cwd, &p.CreatedAt); err != nil {
				return err
			}
			if !projectKeyRe.MatchString(p.ProjectKey) || !filepath.IsAbs(p.Cwd) || p.CreatedAt < 0 {
				return errors.New("invalid project")
			}
			projects = append(projects, p)
			return nil
		})
	})
	return projects, err
}
