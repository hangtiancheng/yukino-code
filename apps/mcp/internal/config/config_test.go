package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigSources(t *testing.T) {
	cfg, err := Parse([]byte(`{
 "mysql":{"url":"mysql://user:p%40ss@[::1]/db"},
 "embedding":{"model":"test","base_url":"https://example.com/v1","api_key":"key"},
 "etcd":{"url":" one:2379, two:2379 "},
 "milvus":{"username":"user","password":"pass"}
 }`))
	if err != nil || cfg.MySQL.URL != "mysql://user:p%40ss@[::1]/db" || cfg.Etcd.URL != "http://one:2379" || cfg.Milvus.Token != "user:pass" || !cfg.Embedding.OK {
		t.Fatal("JSON configuration failed", err)
	}
	home, _ := os.UserHomeDir()
	if cfg.Index.DBPath != filepath.Join(home, ".yukino", "yukino.db") {
		t.Fatal(cfg.Index.DBPath)
	}
	env := dotenvSettings([]byte("export MYSQL_URL='mysql://user:p$word#test@localhost/db' # literal\r\nHOST=\"one\\ntwo\"\nPORT=90000\nDATABASE_URL=pg\nAWS_DEFAULT_REGION=eu\n"))
	cfg = FromEnv(env)
	if cfg.Host != "one\ntwo" || cfg.Port != 3300 || cfg.MySQL.URL != "mysql://user:p$word#test@localhost/db" || cfg.Postgres.URL != "pg" || cfg.Minio.Region != "eu" {
		t.Fatal("dotenv configuration failed")
	}
}

func TestInvalidConfigurationIsRejected(t *testing.T) {
	for _, raw := range []string{`{"mysql":{"dsn":"x"}}`, `{"mysql":{"host":"localhost"}}`, `{"mysql":{"url":false}}`, `{"port":65536}`, `{"port":1.5}`, `{"transport":"sse"}`, `{"embedding":{"price":{"input":1}}}`, `{"shell_path":"/bin/sh"}`, `{"shell_command_prefix":"set -e"}`, `{"sandbox":{"enable_network":false}}`, `{"unknown":true}`, `null`, `[]`, `{} {}`, `{"host":`} {
		if _, err := Parse([]byte(raw)); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}

func TestSelectedFilePrecedence(t *testing.T) {
	previous := Load()
	t.Cleanup(func() { Set(previous) })
	t.Chdir(t.TempDir())
	t.Setenv("HOST", "process")
	for path, data := range map[string]string{".env": "HOST=file\nYUKINO_INDEX_DB=dotenv.db", "config.json": `{"host":"file","index":{"db_path":"json.db"}}`} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PORT", "5555")
	if err := LoadStartup(new("config.json")); err != nil || Load().Index.DBPath != "json.db" || Load().Host != "process" || Load().Port != 5555 {
		t.Fatal("JSON", err)
	}
	if err := LoadStartup(new(".env")); err != nil || Load().Index.DBPath != "dotenv.db" {
		t.Fatal("explicit", err)
	}
}

func TestLoadFileAndFailurePreservesSnapshot(t *testing.T) {
	previous := Load()
	t.Cleanup(func() { Set(previous) })
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"index":{"db_path":"test.db"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := LoadStartup(&path); err != nil {
		t.Fatal(err)
	}
	if Load().Index.DBPath != "test.db" {
		t.Fatal("configuration not installed")
	}
	if err := LoadStartup(new(path + ".missing")); err == nil {
		t.Fatal("missing file accepted")
	}
	if Load().Index.DBPath != "test.db" {
		t.Fatal("failed load replaced configuration")
	}
}

func TestExampleConfiguration(t *testing.T) {
	raw, err := os.ReadFile("../../config.example.json")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Kafka.Brokers == "" || !strings.Contains(cfg.Embedding.Reason, "EMBEDDING_MODEL") {
		t.Fatalf("example: %+v", cfg)
	}
}

func TestTLSValidation(t *testing.T) {
	if _, err := TLS(&TLSConfig{CertFile: "missing"}, "localhost"); err == nil {
		t.Fatal("unpaired client certificate accepted")
	}
	if _, err := TLS(&TLSConfig{CAFile: "missing"}, "localhost"); err == nil {
		t.Fatal("missing CA accepted")
	}
	cfg, err := TLS(&TLSConfig{}, "localhost")
	if err != nil || cfg.InsecureSkipVerify || cfg.ServerName != "localhost" {
		t.Fatalf("TLS defaults: %+v %v", cfg, err)
	}
}
