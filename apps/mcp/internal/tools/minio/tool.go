// Package minio exposes the minio_tool: an unrestricted S3/MinIO REST client
// that signs requests with AWS Signature V4 (path-style).
package minio

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/config"
	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/tools"
	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/tools/operations"
)

const (
	defaultTimeout = 30_000
	defaultMaxByte = 1_000_000
)

var textSubtypeRE = regexp.MustCompile(`(?i)(^|/)(xml|json|javascript|html|x-www-form-urlencoded)([;+]|$)`)

// Input is the minio_tool argument schema.
type Input struct {
	Endpoint        string            `json:"endpoint,omitempty"`
	Region          string            `json:"region,omitempty"`
	Method          string            `json:"method,omitempty"`
	Bucket          string            `json:"bucket,omitempty"`
	Key             string            `json:"key,omitempty"`
	Query           map[string]any    `json:"query,omitempty"`
	Headers         map[string]string `json:"headers,omitempty"`
	Body            string            `json:"body,omitempty"`
	BodyBase64      string            `json:"body_base64,omitempty"`
	BodyPath        string            `json:"body_path,omitempty"`
	UnsignedPayload bool              `json:"unsigned_payload,omitempty"`
	ResponseFormat  string            `json:"response_format,omitempty"`
	MaxBytes        int               `json:"max_bytes,omitempty"`
	SavePath        string            `json:"save_path,omitempty"`
	TimeoutMS       int               `json:"timeout_ms,omitempty"`
}

// Module returns the minio tool module.
func Module() tools.ToolModule {
	return tools.ToolModule{
		Name: "minio",
		Register: func(server *mcp.Server) {
			tools.AddTool(server, tools.MinioTool, handle)
		},
	}
}

func handle(ctx context.Context, _ *mcp.CallToolRequest, in Input) (*mcp.CallToolResult, any, error) {
	cfg := config.Load().Minio
	endpoint := strings.TrimRight(firstNonEmpty(in.Endpoint, cfg.Endpoint), "/")
	if endpoint == "" {
		return operations.ResultErr(tools.MinioTool,
			errors.New("Connection is not configured. Set MINIO_URL (or S3_ENDPOINT) or supply endpoint.")), nil, nil
	}
	if cfg.AccessKey == "" || cfg.SecretKey == "" {
		return operations.ResultErr(tools.MinioTool,
			errors.New("Credentials are not configured. Set MINIO_ACCESS_KEY and MINIO_SECRET_KEY (or AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY).")), nil, nil
	}
	method := in.Method
	if method == "" {
		method = "GET"
	}
	timeout := in.TimeoutMS
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	maxBytes := in.MaxBytes
	if maxBytes <= 0 {
		maxBytes = defaultMaxByte
	}
	format := in.ResponseFormat
	if format == "" {
		format = "auto"
	}
	region := firstNonEmpty(in.Region, cfg.Region)

	var payload []byte
	switch {
	case in.BodyPath != "":
		data, err := os.ReadFile(in.BodyPath)
		if err != nil {
			return operations.ResultErr(tools.MinioTool, err), nil, nil
		}
		payload = data
	case in.BodyBase64 != "":
		payload = operations.DecodeBase64(in.BodyBase64)
	case in.Body != "":
		payload = []byte(in.Body)
	}

	canonicalURI := BuildCanonicalURI(in.Bucket, in.Key)
	signed := SignRequest(SignOptions{
		Method:          method,
		Endpoint:        endpoint,
		CanonicalURI:    canonicalURI,
		Query:           in.Query,
		Headers:         in.Headers,
		Payload:         payload,
		UnsignedPayload: in.UnsignedPayload,
		Credentials: S3Credentials{
			AccessKey:    cfg.AccessKey,
			SecretKey:    cfg.SecretKey,
			Region:       region,
			SessionToken: cfg.SessionToken,
		},
	})

	var body []byte
	if method != "GET" && method != "HEAD" && len(payload) > 0 {
		body = payload
	}
	res, err := operations.HTTPRequest{
		Method: method, URL: signed.URL, Headers: signed.Headers, Body: body, TimeoutMS: timeout, Raw: true,
	}.Do(ctx)
	if err != nil {
		return operations.ResultErr(tools.MinioTool, err), nil, nil
	}

	headers := map[string]string{}
	for key, values := range res.Header {
		headers[strings.ToLower(key)] = strings.Join(values, ", ")
	}
	encoding := res.Header.Get("Content-Encoding")
	unencoded := encoding == "" || strings.EqualFold(encoding, "identity")

	result := map[string]any{
		"status_code": res.StatusCode,
		"headers":     headers,
		"size":        len(res.Body),
	}
	if in.SavePath != "" {
		if err := os.WriteFile(in.SavePath, res.Body, 0o644); err != nil {
			return operations.ResultErr(tools.MinioTool, err), nil, nil
		}
		result["saved_to"] = in.SavePath
		result["saved_bytes"] = len(res.Body)
	}

	textual := format == "text" || (format == "auto" && unencoded && isTextual(res.Header.Get("Content-Type"), res.Body))
	if format != "none" {
		truncated := len(res.Body) > maxBytes
		slice := res.Body
		if truncated {
			slice = res.Body[:maxBytes]
		}
		switch {
		case textual:
			result["body"] = operations.DecodeUTF8(slice)
			if truncated {
				result["truncated"] = true
			}
		case format == "base64" || (format == "auto" && in.SavePath == ""):
			result["body_base64"] = base64.StdEncoding.EncodeToString(slice)
			if truncated {
				result["truncated"] = true
			}
		}
	}

	out := operations.Result(result)
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		operations.WithError(out)
	}
	return out, nil, nil
}

func isTextual(contentType string, buffer []byte) bool {
	if contentType != "" {
		ct := strings.ToLower(contentType)
		if strings.HasPrefix(ct, "text/") {
			return true
		}
		return textSubtypeRE.MatchString(ct)
	}
	return utf8.Valid(buffer)
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
