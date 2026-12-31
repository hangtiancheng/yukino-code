package operations

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// HTTPPassthroughAuth carries the configured bearer/basic credentials.
type HTTPPassthroughAuth struct {
	Token    string
	Username string
	Password string
}

// HTTPPassthroughRequest is one normalized HTTP-passthrough call.
type HTTPPassthroughRequest struct {
	BaseURL   string
	Path      string
	Method    string
	Params    map[string]any
	Body      any // nil | string | any JSON-serializable value
	Headers   map[string]string
	TimeoutMS int
}

// HTTPPassthroughOutcome is the normalized response.
type HTTPPassthroughOutcome struct {
	StatusCode int
	Data       any
	IsError    bool
}

func isAbsoluteHTTP(path string) bool {
	lower := strings.ToLower(path)
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}

// RunHTTPPassthrough executes one authenticated HTTP-passthrough call. It is a
// port of runHttpPassthrough: it resolves the base URL, applies configured
// bearer/basic authentication, sends the request and normalizes the response.
// isAPIError, when non-nil, lets a backend flag an in-band error on an
// otherwise 2xx response (e.g. Prometheus `status:"error"`).
func RunHTTPPassthrough(
	ctx context.Context,
	configuredBaseURL string,
	envName string,
	auth HTTPPassthroughAuth,
	req HTTPPassthroughRequest,
	isAPIError func(any) bool,
) (HTTPPassthroughOutcome, error) {
	base := req.BaseURL
	if base == "" {
		base = configuredBaseURL
	}
	if base == "" && !isAbsoluteHTTP(req.Path) {
		return HTTPPassthroughOutcome{}, fmt.Errorf("Connection is not configured. Set %s or supply base_url.", envName)
	}

	raw := req.Path
	if !isAbsoluteHTTP(req.Path) {
		raw = strings.TrimRight(base, "/") + "/" + strings.TrimLeft(req.Path, "/")
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return HTTPPassthroughOutcome{}, fmt.Errorf("invalid URL %q: %w", raw, err)
	}
	query := parsed.Query()
	for _, key := range SortedKeys(req.Params) {
		value := req.Params[key]
		if arr, ok := value.([]any); ok {
			for _, entry := range arr {
				query.Add(key, jsonValueToString(entry))
			}
			continue
		}
		query.Add(key, jsonValueToString(value))
	}
	parsed.RawQuery = query.Encode()

	headers := map[string]string{}
	if auth.Token != "" {
		headers["Authorization"] = "Bearer " + auth.Token
	} else if auth.Username != "" || auth.Password != "" {
		headers["Authorization"] = "Basic " + base64.StdEncoding.EncodeToString([]byte(auth.Username+":"+auth.Password))
	}
	var bodyBytes []byte
	if raw, ok := req.Body.(json.RawMessage); ok {
		if len(raw) == 0 {
			req.Body = nil
		} else {
			var text string
			if raw[0] == '"' && json.Unmarshal(raw, &text) == nil {
				req.Body = text
			}
		}
	}
	if req.Body != nil {
		if req.Method == "GET" || req.Method == "HEAD" {
			return HTTPPassthroughOutcome{}, fmt.Errorf("Request with GET/HEAD method cannot have body.")
		}
		if s, ok := req.Body.(string); ok {
			bodyBytes = []byte(s)
			headers["Content-Type"] = "text/plain;charset=UTF-8"
		} else {
			b, mErr := json.Marshal(req.Body)
			if mErr != nil {
				return HTTPPassthroughOutcome{}, mErr
			}
			bodyBytes = b
			headers["Content-Type"] = "application/json"
		}
	}
	resp, err := HTTPRequest{
		Method: req.Method, URL: parsed.String(), Headers: MergeHeaders(headers, req.Headers),
		Body: bodyBytes, TimeoutMS: req.TimeoutMS,
	}.Do(ctx)
	if err != nil {
		return HTTPPassthroughOutcome{}, err
	}
	data := ParseJSONOrText(resp.Body)
	apiError := false
	if isAPIError != nil {
		apiError = isAPIError(data)
	}
	return HTTPPassthroughOutcome{
		StatusCode: resp.StatusCode,
		Data:       data,
		IsError:    resp.StatusCode < 200 || resp.StatusCode >= 300 || apiError,
	}, nil
}

// jsonValueToString formats a decoded JSON scalar the way JavaScript's
// String(value) does, so query parameters match the TypeScript build.
func jsonValueToString(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case bool:
		return strconv.FormatBool(v)
	case float64:
		if v == 0 {
			return "0"
		}
		if math.Abs(v) >= 1e-6 && math.Abs(v) < 1e21 {
			return strconv.FormatFloat(v, 'f', -1, 64)
		}
		text := strconv.FormatFloat(v, 'e', -1, 64)
		mantissa, exponent, _ := strings.Cut(text, "e")
		number, _ := strconv.Atoi(exponent)
		if number >= 0 {
			return mantissa + "e+" + strconv.Itoa(number)
		}
		return mantissa + "e" + strconv.Itoa(number)
	case json.Number:
		return v.String()
	case nil:
		return ""
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return fmt.Sprintf("%v", v)
		}
		return string(b)
	}
}

// SortedKeys returns the map keys in sorted order, for deterministic query and
// header emission.
func SortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// MergeHeaders applies caller overrides case-insensitively, as HTTP requires.
func MergeHeaders(base, overrides map[string]string) map[string]string {
	headers := make(map[string]string, len(base)+len(overrides))
	for _, source := range []map[string]string{base, overrides} {
		for _, key := range SortedKeys(source) {
			headers[http.CanonicalHeaderKey(key)] = source[key]
		}
	}
	return headers
}

// HTTPRequest is a single call to a backend. Raw requests preserve the signed
// object path and content encoding.
type HTTPRequest struct {
	Method    string
	URL       string
	Headers   map[string]string
	Body      []byte
	TimeoutMS int
	Raw       bool
}

type HTTPResult struct {
	StatusCode int
	Header     http.Header
	Body       []byte
}

var backendClient = &http.Client{
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (r HTTPRequest) Do(ctx context.Context) (HTTPResult, error) {
	timeout := time.Duration(r.TimeoutMS) * time.Millisecond
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, r.Method, r.URL, bytes.NewReader(r.Body))
	if err != nil {
		return HTTPResult{}, err
	}
	for key, value := range r.Headers {
		req.Header.Set(key, value)
	}
	if r.Raw {
		if req.Header.Get("Accept-Encoding") == "" {
			req.Header.Set("Accept-Encoding", "identity")
		}
	} else {
		req.URL = (&url.URL{}).ResolveReference(req.URL)
	}

	resp, err := backendClient.Do(req)
	if err != nil {
		return HTTPResult{}, err
	}
	defer resp.Body.Close()
	var body io.Reader = resp.Body
	// net/http only decompresses gzip when it added Accept-Encoding itself.
	if !r.Raw && resp.Body != http.NoBody && strings.EqualFold(resp.Header.Get("Content-Encoding"), "gzip") {
		decoded, err := gzip.NewReader(resp.Body)
		if err != nil {
			return HTTPResult{}, err
		}
		defer decoded.Close()
		body = decoded
		resp.Header.Del("Content-Encoding")
		resp.Header.Del("Content-Length")
	}
	raw, err := io.ReadAll(body)
	if err != nil {
		return HTTPResult{}, err
	}
	return HTTPResult{StatusCode: resp.StatusCode, Header: resp.Header, Body: raw}, nil
}

// ParseJSONOrText returns the body parsed as JSON when it is valid JSON, and
// the raw string otherwise. It mirrors the `try { JSON.parse } catch {}`
// pattern used across the TypeScript tools.
func ParseJSONOrText(body []byte) any {
	body = bytes.TrimPrefix(body, []byte("\ufeff"))
	if len(body) == 0 {
		return DecodeUTF8(body)
	}
	if !json.Valid(body) {
		return DecodeUTF8(body)
	}
	var data any
	if err := json.Unmarshal(body, &data); err != nil {
		return DecodeUTF8(body)
	}
	return data
}

// JoinURL builds an absolute URL from a base and a path. When path is already
// an absolute http(s) URL it is returned as-is; otherwise base and path are
// joined with a single slash.
func JoinURL(base, path string) string {
	if isAbsoluteHTTP(path) {
		return path
	}
	return strings.TrimRight(base, "/") + "/" + strings.TrimLeft(path, "/")
}

// IsAbsoluteHTTP reports whether path is an absolute http(s) URL.
func IsAbsoluteHTTP(path string) bool { return isAbsoluteHTTP(path) }

// JSONValueToString formats a decoded JSON scalar the way JavaScript's
// String(value) does. It is exported for tools that build query parameters
// from arbitrary scalar maps (e.g. ClickHouse params/settings).
func JSONValueToString(value any) string { return jsonValueToString(value) }
