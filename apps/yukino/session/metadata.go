package session

import (
	"errors"
	"unicode/utf16"
	"unicode/utf8"
)

type Metadata struct {
	Name     string   `json:"name,omitempty"`
	Tags     []string `json:"tags,omitempty"`
	Archived bool     `json:"archived,omitempty"`
}

type MetadataUpdate struct {
	Name     *string  `json:"name,omitempty"`
	Tags     []string `json:"tags,omitzero"`
	Archived *bool    `json:"archived,omitempty"`
}

func validMetadataText(s string) bool { return validText(s, MaxMetadataText) }
func validText(s string, limit int) bool {
	if !utf8.ValidString(s) {
		return false
	}
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
		if n > limit {
			return false
		}
	}
	return true
}
func (m MetadataUpdate) validate() error {
	if m.Name != nil && !validMetadataText(*m.Name) {
		return errors.New("invalid session name (maximum 256 UTF-16 code units)")
	}
	if len(m.Tags) > 64 {
		return errors.New("too many session tags")
	}
	for _, tag := range m.Tags {
		if tag == "" || !validMetadataText(tag) {
			return errors.New("invalid session tag")
		}
	}
	return nil
}

func UpdateMetadata(cwd, id string, update MetadataUpdate) error {
	if err := update.validate(); err != nil {
		return err
	}
	return appendRecord(SessionFilePath(cwd, id), cwd, nil, nil, &update)
}

func (m *Manager) Rename(name string) error {
	update := MetadataUpdate{Name: &name}
	if err := update.validate(); err != nil {
		return err
	}
	if err := appendRecordExpected(SessionFilePath(m.Cwd, m.ID), m.Cwd, nil, nil, &update, m.Revision()); err != nil {
		return err
	}
	return m.Refresh()
}
