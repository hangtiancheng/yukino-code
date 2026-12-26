// Package config resolves MCP settings before backend initialization.
package config

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
)

type EmbeddingConfig struct {
	Model   string
	BaseURL string
	APIKey  string
}

type EmbeddingConfigResult struct {
	OK     bool
	Config EmbeddingConfig
	Reason string
}

type RedisConfig struct {
	URL string
}

type IndexConfig struct {
	DBPath string
}

type GitHubConfig struct {
	NativeToken     string
	EnterpriseToken string
	Token           string
	BaseURL         string
	Hostname        string
}

type MinioConfig struct {
	Endpoint     string
	AccessKey    string
	SecretKey    string
	Region       string
	SessionToken string
}

type ClickhouseConfig struct {
	URL      string
	Username string
	Password string
	Database string
}

type EtcdConfig struct {
	URL string
}

type MilvusConfig struct{ URL, Token, Database string }

type GrafanaConfig struct {
	BaseURL  string
	Token    string
	Username string
	Password string
}

type TLSConfig struct {
	CAFile             string `json:"ca_file"`
	CertFile           string `json:"cert_file"`
	KeyFile            string `json:"key_file"`
	ServerName         string `json:"server_name"`
	InsecureSkipVerify bool   `json:"insecure_skip_verify"`
}

type KafkaConfig struct {
	Brokers          string
	ClientID         string
	Username         string
	Password         string
	SASLMechanism    string
	SecurityProtocol string
}

type PrometheusConfig struct {
	BaseURL  string
	Token    string
	Username string
	Password string
}

type PostgresConfig struct {
	URL string
}

type MySQLConfig struct{ URL string }

type MongoDBConfig struct {
	URL      string
	Database string
}

type AppConfig struct {
	Embedding  EmbeddingConfigResult
	Index      IndexConfig
	Redis      RedisConfig
	GitHub     GitHubConfig
	Postgres   PostgresConfig
	MySQL      MySQLConfig
	MongoDB    MongoDBConfig
	Prometheus PrometheusConfig
	Grafana    GrafanaConfig
	Minio      MinioConfig
	Clickhouse ClickhouseConfig
	Etcd       EtcdConfig
	Milvus     MilvusConfig
	Kafka      KafkaConfig
	DocsDir    string
	Host       string
	Port       int
	Transport  string
}

var current atomic.Pointer[AppConfig]

func init()               { Set(Defaults()) }
func Defaults() AppConfig { return FromEnv(nil) }
func Set(cfg AppConfig)   { current.Store(&cfg) }
func Load() AppConfig     { return *current.Load() }

func FromEnv(env map[string]string) AppConfig {
	get := func(keys ...string) string {
		for _, key := range keys {
			if v := env[key]; strings.TrimSpace(v) != "" {
				return v
			}
		}
		return ""
	}
	endpoint := func(keys ...string) string { return strings.TrimRight(get(keys...), "/") }
	home, _ := os.UserHomeDir()
	port, err := strconv.Atoi(strings.TrimSpace(get("PORT")))
	if err != nil || port < 1 || port > 65535 {
		port = 3300
	}
	transport := "stdio"
	if env["MCP_TRANSPORT"] == "http" {
		transport = "http"
	}
	token := get("MILVUS_TOKEN")
	if token == "" && (get("MILVUS_USERNAME") != "" || get("MILVUS_PASSWORD") != "") {
		token = get("MILVUS_USERNAME") + ":" + get("MILVUS_PASSWORD")
	}
	return AppConfig{
		Host:      cmp.Or(get("HOST"), "127.0.0.1"),
		Port:      port,
		Transport: transport,
		Index:     IndexConfig{DBPath: cmp.Or(get("YUKINO_INDEX_DB"), filepath.Join(home, ".yukino", "yukino.db"))},
		DocsDir:   cmp.Or(get("YUKINO_DOCS_DIR"), filepath.Join(home, ".yukino", "docs")),
		Embedding: resolveEmbedding(EmbeddingConfig{
			Model:   get("EMBEDDING_MODEL"),
			BaseURL: get("EMBEDDING_BASE_URL"),
			APIKey:  get("EMBEDDING_API_KEY", "OPENAI_API_KEY"),
		}, cmp.Or(get("EMBEDDING_PROTOCOL"), "openai")),
		GitHub: GitHubConfig{
			NativeToken:     get("GH_TOKEN"),
			EnterpriseToken: get("GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN"),
			Token:           strings.TrimSpace(get("GITHUB_TOKEN", "GH_TOKEN")),
			BaseURL:         endpoint("GITHUB_BASE_URL"),
			Hostname:        get("GH_HOST"),
		},
		Redis:    RedisConfig{URL: cmp.Or(get("REDIS_URL"), "redis://localhost:6379")},
		Postgres: PostgresConfig{URL: get("POSTGRES_URL", "POSTGRESQL_URL", "DATABASE_URL")},
		MySQL:    MySQLConfig{URL: get("MYSQL_URL")},
		MongoDB:  MongoDBConfig{URL: get("MONGODB_URL"), Database: get("MONGODB_DATABASE")},
		Prometheus: PrometheusConfig{
			BaseURL:  endpoint("PROMETHEUS_BASE_URL", "PROMETHEUS_URL"),
			Token:    get("PROMETHEUS_TOKEN"),
			Username: get("PROMETHEUS_USERNAME"),
			Password: get("PROMETHEUS_PASSWORD"),
		},
		Grafana: GrafanaConfig{
			BaseURL:  endpoint("GRAFANA_BASE_URL", "GRAFANA_URL"),
			Token:    get("GRAFANA_TOKEN", "GRAFANA_API_KEY"),
			Username: get("GRAFANA_USERNAME"),
			Password: get("GRAFANA_PASSWORD"),
		},
		Minio: MinioConfig{
			Endpoint:     endpoint("MINIO_URL", "S3_ENDPOINT"),
			AccessKey:    get("MINIO_ACCESS_KEY", "AWS_ACCESS_KEY_ID"),
			SecretKey:    get("MINIO_SECRET_KEY", "AWS_SECRET_ACCESS_KEY"),
			SessionToken: get("MINIO_SESSION_TOKEN", "AWS_SESSION_TOKEN"),
			Region:       cmp.Or(get("MINIO_REGION", "AWS_REGION", "AWS_DEFAULT_REGION"), "us-east-1"),
		},
		Clickhouse: ClickhouseConfig{
			URL:      endpoint("CLICKHOUSE_URL", "CLICKHOUSE_HTTP_URL"),
			Username: get("CLICKHOUSE_USER"),
			Password: get("CLICKHOUSE_PASSWORD"),
			Database: get("CLICKHOUSE_DATABASE"),
		},
		Etcd:   EtcdConfig{URL: normalizeEtcdURL(get("ETCD_URL", "ETCD_ENDPOINTS"))},
		Milvus: MilvusConfig{URL: endpoint("MILVUS_URL", "MILVUS_ADDRESS"), Token: token, Database: get("MILVUS_DATABASE")},
		Kafka: KafkaConfig{
			Brokers:          get("KAFKA_BROKERS"),
			ClientID:         cmp.Or(get("KAFKA_CLIENT_ID"), "yukino-mcp"),
			Username:         get("KAFKA_USERNAME"),
			Password:         get("KAFKA_PASSWORD"),
			SASLMechanism:    get("KAFKA_SASL_MECHANISM"),
			SecurityProtocol: get("KAFKA_SECURITY_PROTOCOL"),
		},
	}
}

func resolveEmbedding(cfg EmbeddingConfig, protocol string) EmbeddingConfigResult {
	if protocol != "openai" {
		return EmbeddingConfigResult{Reason: fmt.Sprintf("unsupported EMBEDDING_PROTOCOL %q (only openai is supported)", protocol)}
	}
	var missing []string
	if strings.TrimSpace(cfg.Model) == "" {
		missing = append(missing, "EMBEDDING_MODEL")
	}
	if strings.TrimSpace(cfg.BaseURL) == "" {
		missing = append(missing, "EMBEDDING_BASE_URL")
	}
	if strings.TrimSpace(cfg.APIKey) == "" {
		missing = append(missing, "EMBEDDING_API_KEY (or OPENAI_API_KEY)")
	}
	if len(missing) > 0 {
		return EmbeddingConfigResult{Reason: "missing environment variables: " + strings.Join(missing, ", ")}
	}
	return EmbeddingConfigResult{OK: true, Config: cfg}
}

func normalizeEtcdURL(raw string) string {
	first, _, _ := strings.Cut(raw, ",")
	first = strings.TrimSpace(first)
	if first == "" {
		return ""
	}
	if !strings.HasPrefix(strings.ToLower(first), "http://") && !strings.HasPrefix(strings.ToLower(first), "https://") {
		first = "http://" + first
	}
	return strings.TrimRight(first, "/")
}
