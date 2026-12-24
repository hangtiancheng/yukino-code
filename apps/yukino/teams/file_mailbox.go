package teams

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
)

var mailboxMemberPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

type FileMailBox struct{ baseDir string }
type FileMailMessage struct {
	From      string `json:"from"`
	Text      string `json:"text"`
	Timestamp string `json:"timestamp"`
	Read      bool   `json:"read"`
	Type      string `json:"type,omitempty"`
	RequestID string `json:"requestId,omitempty"`
	Approve   *bool  `json:"approve,omitempty"`
}

func NewFileMailMessage(from, text string) FileMailMessage {
	return FileMailMessage{From: from, Text: text, Timestamp: isoTimestamp()}
}

// isoTimestamp renders the current time exactly like JavaScript's
// Date.toISOString(): UTC with three millisecond digits.
func isoTimestamp() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
}
func NewFileMailBox(baseDir string) *FileMailBox {
	return &FileMailBox{baseDir: baseDir}
}

const MaxReadMessages = 500

func (mb *FileMailBox) Send(recipient string, msg FileMailMessage) error {
	if msg.Timestamp == "" {
		msg.Timestamp = isoTimestamp()
	}
	return mb.Requeue(recipient, []FileMailMessage{msg})
}
func (mb *FileMailBox) Requeue(agentID string, messages []FileMailMessage) error {
	if !mailboxMemberPattern.MatchString(agentID) {
		return fmt.Errorf("Invalid mailbox member name")
	}
	if len(messages) == 0 {
		return nil
	}
	return storage.Write(func(tx *sql.Tx) error {
		stmt, err := tx.Prepare("INSERT INTO mailbox(team,recipient,payload) VALUES(?,?,?)")
		if err != nil {
			return err
		}
		defer stmt.Close()
		for _, msg := range messages {
			msg.Read = false
			data, err := json.Marshal(msg)
			if err != nil {
				return err
			}
			if _, err = stmt.Exec(mb.baseDir, agentID, string(data)); err != nil {
				return err
			}
		}
		return nil
	})
}
func (mb *FileMailBox) ReadUnread(agentID string) ([]FileMailMessage, error) {
	return mb.ReceiveMatching(agentID, nil)
}
func (mb *FileMailBox) MarkAllRead(agentID string) error {
	_, err := mb.ReceiveMatching(agentID, func(FileMailMessage) bool { return true })
	return err
}
func (mb *FileMailBox) ReceiveMatching(agentID string, match func(FileMailMessage) bool) ([]FileMailMessage, error) {
	if !mailboxMemberPattern.MatchString(agentID) {
		return nil, fmt.Errorf("Invalid mailbox member name")
	}
	var messages []FileMailMessage
	operation := storage.Read
	if match != nil {
		operation = storage.Update
	}
	err := operation(func(tx *sql.Tx) error {
		var ids []int64
		err := storage.Query(tx, "SELECT seq,payload FROM mailbox WHERE team=? AND recipient=? AND read=0 ORDER BY seq", func(rows *sql.Rows) error {
			var id int64
			var data []byte
			if err := rows.Scan(&id, &data); err != nil {
				return err
			}
			var msg FileMailMessage
			var fields map[string]any
			if err := json.Unmarshal(data, &fields); err != nil {
				return err
			}
			for _, key := range []string{"from", "text", "timestamp"} {
				if _, ok := fields[key].(string); !ok {
					return fmt.Errorf("invalid mailbox field %s", key)
				}
			}
			if err := json.Unmarshal(data, &msg); err != nil {
				return err
			}
			if match == nil || match(msg) {
				msg.Read = match != nil
				messages = append(messages, msg)
				ids = append(ids, id)
			}
			return nil
		}, mb.baseDir, agentID)
		if err != nil || match == nil || len(ids) == 0 {
			return err
		}
		stmt, err := tx.Prepare("UPDATE mailbox SET read=1 WHERE seq=?")
		if err != nil {
			return err
		}
		defer stmt.Close()
		for _, id := range ids {
			if _, err = stmt.Exec(id); err != nil {
				return err
			}
		}
		_, err = tx.Exec("DELETE FROM mailbox WHERE team=? AND recipient=? AND read=1 AND seq<=(SELECT seq FROM mailbox WHERE team=? AND recipient=? AND read=1 ORDER BY seq DESC LIMIT 1 OFFSET ?)", mb.baseDir, agentID, mb.baseDir, agentID, MaxReadMessages)
		return err
	})
	if err != nil {
		return nil, err
	}
	return messages, nil
}
