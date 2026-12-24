package mcp

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
)

const maxCredentialBytes = 64 << 10

var errCredential = errors.New("invalid private MCP OAuth credentials")

type OAuthTokens struct {
	AccessToken  string   `json:"access_token"`
	TokenType    string   `json:"token_type"`
	RefreshToken string   `json:"refresh_token,omitempty"`
	IDToken      string   `json:"id_token,omitempty"`
	Scope        string   `json:"scope,omitempty"`
	Issuer       string   `json:"issuer,omitempty"`
	ExpiresIn    *float64 `json:"expires_in,omitempty"`
}
type StoredCredentials struct {
	Binding   string         `json:"binding"`
	Redirect  string         `json:"redirect,omitempty"`
	Client    map[string]any `json:"client,omitempty"`
	Tokens    *OAuthTokens   `json:"tokens,omitempty"`
	ExpiresAt *float64       `json:"expiresAt,omitempty"`
}

type TokenStore struct{ key, binding string }

func NewTokenStore(directory, binding string) (*TokenStore, error) {
	if !filepath.IsAbs(directory) || binding == "" {
		return nil, errors.New("MCP OAuth requires an absolute token directory and a binding")
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode([]string{filepath.Clean(directory), binding}); err != nil {
		return nil, err
	}
	key := sha256.Sum256(bytes.TrimSuffix(b.Bytes(), []byte{'\n'}))
	return &TokenStore{key: fmt.Sprintf("%x", key), binding: binding}, nil
}

func (s *TokenStore) valid(v StoredCredentials) bool {
	if v.Binding != s.binding || s.binding == "" {
		return false
	}
	if v.Client != nil {
		id, _ := v.Client["client_id"].(string)
		if id == "" {
			return false
		}
	}
	return v.Tokens == nil || v.Tokens.AccessToken != "" && v.Tokens.TokenType != ""
}

func (s *TokenStore) Read() (*StoredCredentials, error) {
	var raw *string
	err := storage.Read(func(tx *sql.Tx) error {
		return tx.QueryRow("SELECT CASE WHEN length(CAST(payload AS BLOB))<=? THEN payload ELSE '' END FROM credentials WHERE key=?", maxCredentialBytes, s.key).Scan(&raw)
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, errCredential
	}
	if raw == nil {
		return nil, nil
	}
	var v StoredCredentials
	decoder := json.NewDecoder(strings.NewReader(*raw))
	decoder.DisallowUnknownFields()
	if !json.Valid([]byte(*raw)) || decoder.Decode(&v) != nil || !s.valid(v) {
		return nil, errCredential
	}
	return &v, nil
}

func (s *TokenStore) Write(v StoredCredentials) error {
	if !s.valid(v) {
		return errCredential
	}
	raw, err := json.Marshal(v)
	if err != nil || len(raw) > maxCredentialBytes {
		return errCredential
	}
	return storage.Write(func(tx *sql.Tx) error {
		if _, err := tx.Exec("PRAGMA secure_delete=ON"); err != nil {
			return err
		}
		_, err := tx.Exec("INSERT INTO credentials(key,payload) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET payload=excluded.payload", s.key, string(raw))
		return err
	})
}
func (s *TokenStore) Clear() error {
	return storage.Update(func(tx *sql.Tx) error {
		if _, err := tx.Exec("PRAGMA secure_delete=ON"); err != nil {
			return err
		}
		_, err := tx.Exec("DELETE FROM credentials WHERE key=?", s.key)
		return err
	})
}
