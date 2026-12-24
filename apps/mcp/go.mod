module github.com/hangtiancheng/yukino-code/apps/mcp

go 1.27.3

require (
	github.com/go-mysql-org/go-mysql v1.17.1
	github.com/google/jsonschema-go v0.4.4
	github.com/jackc/pgx/v5 v5.13.0
	github.com/modelcontextprotocol/go-sdk v1.9.1
	github.com/openai/openai-go v1.12.0
	github.com/redis/go-redis/v9 v9.24.1
	github.com/tidwall/jsonc v0.3.4
	github.com/twmb/franz-go v1.22.4
	github.com/twmb/franz-go/pkg/kadm v1.20.1
	github.com/twmb/franz-go/pkg/kfake v0.0.0-20261221233615-69d417b2f03a
	go.mongodb.org/mongo-driver/v2 v2.11.0
	golang.org/x/text v0.45.0
	modernc.org/sqlite v1.64.0
)

require (
	filippo.io/edwards25519 v1.2.0 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/coreos/go-semver v0.3.1 // indirect
	github.com/davecgh/go-spew v1.1.2-0.20180830191138-d8f796af33cc // indirect
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/goccy/go-json v0.12.0 // indirect
	github.com/google/pprof v0.0.0-20261213200306-ca7c90aa472b // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/klauspost/compress v1.21.0 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/ncruces/go-strftime v1.2.2 // indirect
	github.com/pierrec/lz4/v4 v4.2.0 // indirect
	github.com/pingcap/errors v0.11.5-0.20260310054046-9c8b3586e4b2 // indirect
	github.com/pingcap/log v1.1.1-0.20260227082333-572e590d08f1 // indirect
	github.com/pingcap/tidb/pkg/parser v0.0.0-20261222015347-771b32305b29 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	github.com/segmentio/asm v1.2.1 // indirect
	github.com/segmentio/encoding v0.5.4 // indirect
	github.com/shopspring/decimal v1.6.0 // indirect
	github.com/tidwall/gjson v1.22.0 // indirect
	github.com/tidwall/match v1.2.2 // indirect
	github.com/tidwall/pretty v1.3.2 // indirect
	github.com/tidwall/sjson v1.2.12 // indirect
	github.com/twmb/franz-go/pkg/kmsg v1.15.3 // indirect
	github.com/xdg-go/scram v1.4.1 // indirect
	github.com/xdg-go/stringprep v1.0.5 // indirect
	github.com/yosida95/uritemplate/v3 v3.0.2 // indirect
	github.com/youmark/pkcs8 v0.0.0-20240726163527-a2c0da244d78 // indirect
	go.uber.org/atomic v1.12.0 // indirect
	go.uber.org/multierr v1.11.0 // indirect
	go.uber.org/zap v1.28.0 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/crypto v0.62.0 // indirect
	golang.org/x/net v0.65.0 // indirect
	golang.org/x/oauth2 v0.38.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/time v0.16.0 // indirect
	gopkg.in/natefinch/lumberjack.v2 v2.2.1 // indirect
	modernc.org/libc v1.83.3 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.13.2 // indirect
)

// The upstream parser declares this unused driver; exclude it from the build list.
exclude github.com/go-sql-driver/mysql v1.7.1
