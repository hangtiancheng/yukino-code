package llm

import (
	"errors"
	"strconv"
	"strings"
)

// cacheStatusReasons mirrors CACHE_STATUS_REASONS; anything else sanitizes to
// guard_blocked so host internals never leak into status output.
var cacheStatusReasons = map[string]bool{
	"disabled": true, "disposed": true, "paused": true, "budget_limited": true,
	"user_stopped": true, "host_exit": true, "trust_revoked": true,
	"no_main_request": true, "thinking_change": true, "output_change": true,
	"system_change": true, "branch_change": true, "schema_change": true,
	"unsafe_schema": true, "compaction": true, "request_failed": true,
	"interrupted": true, "run_not_successful": true, "foreground_active": true,
	"mode_mismatch": true, "unsafe_snapshot": true, "unsupported_replay": true,
	"below_min_length": true, "max_idle": true, "expired_or_unknown_cache": true,
	"deduplicated": true, "cancelling_previous": true, "unconfirmed_cache": true,
	"cancelled": true, "model_change": true,
}

func safeStatusReason(reason string) string {
	if reason == "" || cacheStatusReasons[reason] {
		return reason
	}
	return "guard_blocked"
}

type RuntimeCacheStatus struct {
	Policy      CachePolicy   `json:"policy"`
	WarmingMode string        `json:"warmingMode"`
	Warming     WarmingStatus `json:"warming"`
}

// UsageStatus is the JSON shape of UsageSnapshotSchema.
type UsageStatus struct {
	ReasoningTokens          *int           `json:"reasoningTokens,omitempty"`
	InputTokens              int            `json:"inputTokens"`
	OutputTokens             int            `json:"outputTokens"`
	CacheReadInputTokens     int            `json:"cacheReadInputTokens"`
	CacheCreationInputTokens int            `json:"cacheCreationInputTokens"`
	CacheCreationByTTL       map[string]int `json:"cacheCreationByTTL,omitempty"`
}

type RuntimeRequestStatus struct {
	RunID             string       `json:"runId"`
	SessionID         string       `json:"sessionId"`
	Model             string       `json:"model"`
	ContextWindow     int          `json:"contextWindow"`
	StartedAt         int64        `json:"startedAt"`
	ObservedAt        int64        `json:"observedAt"`
	Usage             *UsageStatus `json:"usage"`
	UsageComplete     bool         `json:"usageComplete"`
	InputTotalTokens  *int         `json:"inputTotalTokens"`
	CachePrefixTokens *int         `json:"cachePrefixTokens"`
	ContextTokens     *int         `json:"contextTokens"`
}

// RuntimeStatus mirrors runtime/status.ts RuntimeStatus; it feeds the remote
// runtime_status notification.
type RuntimeStatus struct {
	ObservedAt    int64                 `json:"observedAt"`
	SessionID     string                `json:"sessionId"`
	Model         string                `json:"model"`
	ContextWindow int                   `json:"contextWindow"`
	Request       *RuntimeRequestStatus `json:"request"`
	Cache         RuntimeCacheStatus    `json:"cache"`
}

func totalTokens(tokens ...int) *int {
	sum := 0
	for _, value := range tokens {
		if value < 0 || value > maxSafeInteger {
			return nil
		}
		sum += value
	}
	return &sum
}

// GetRuntimeStatus mirrors getRuntimeStatus.
func (c *RuntimeCacheController) GetRuntimeStatus() RuntimeStatus {
	status := RuntimeStatus{
		ObservedAt:    c.now(),
		SessionID:     c.sessionID,
		Model:         c.provider.Model,
		ContextWindow: c.contextWindow,
		Cache:         c.GetStatus(),
	}
	observation := c.Requests.GetObservation()
	if observation == nil {
		return status
	}
	request := &RuntimeRequestStatus{
		RunID:         observation.RunID,
		SessionID:     observation.SessionID,
		Model:         observation.Model,
		ContextWindow: observation.ContextWindow,
		StartedAt:     observation.StartedAt,
		ObservedAt:    observation.ObservedAt,
		UsageComplete: observation.UsageComplete,
	}
	if usage := observation.Usage; usage != nil {
		request.Usage = &UsageStatus{
			ReasoningTokens:          usage.ReasoningTokens,
			InputTokens:              usage.InputTokens,
			OutputTokens:             usage.OutputTokens,
			CacheReadInputTokens:     usage.CacheReadTokens,
			CacheCreationInputTokens: usage.CacheCreationTokens,
			CacheCreationByTTL:       usage.CacheCreationByTTL,
		}
		request.InputTotalTokens = totalTokens(usage.InputTokens, usage.CacheReadTokens, usage.CacheCreationTokens)
		request.CachePrefixTokens = totalTokens(usage.CacheReadTokens, usage.CacheCreationTokens)
		request.ContextTokens = totalTokens(usage.InputTokens, usage.OutputTokens, usage.CacheReadTokens, usage.CacheCreationTokens)
	}
	status.Request = request
	return status
}

// FormatRuntimeStatus mirrors formatRuntimeStatus for the /status command.
func FormatRuntimeStatus(status RuntimeStatus) string {
	inputTotal, output, completion := "unknown", "unknown", ""
	prefix := "unknown"
	if request := status.Request; request != nil {
		if request.InputTotalTokens != nil {
			inputTotal = strconv.Itoa(*request.InputTotalTokens)
		}
		if request.Usage != nil {
			output = strconv.Itoa(request.Usage.OutputTokens)
		}
		if request.UsageComplete {
			completion = " · complete"
		} else {
			completion = " · partial"
		}
		if request.CachePrefixTokens != nil {
			prefix = strconv.Itoa(*request.CachePrefixTokens)
		}
	}
	cacheLine := "Cache: " + status.Cache.Policy.Mode
	if ttl := status.Cache.Policy.TTLSeconds; ttl != nil {
		cacheLine += " · TTL " + strconv.Itoa(*ttl) + "s"
	}
	warmingLine := "Warming: " + status.Cache.WarmingMode + " / " + status.Cache.Warming.State
	if reason := status.Cache.Warming.SkipReason; reason != "" {
		warmingLine += " · " + reason
	}
	return strings.Join([]string{
		"Context (last actual request): " + inputTotal + " in / " + output + " out" + completion,
		"Cache prefix: " + prefix + " tokens",
		cacheLine,
		warmingLine,
	}, "\n")
}

// ControlRuntimeWarming mirrors controlRuntimeWarming for the /warming command.
func ControlRuntimeWarming(cache *RuntimeCacheController, action string) (string, error) {
	command := strings.ToLower(strings.TrimSpace(action))
	switch command {
	case "stop":
		cache.Pause("user_stopped")
	case "resume":
		cache.Resume()
	case "", "status":
	default:
		return "", errors.New("Usage: /warming [status|stop|resume]")
	}
	status := cache.GetStatus()
	line := "Warming: " + status.WarmingMode + " / " + status.Warming.State
	if status.Warming.SkipReason != "" {
		line += " · " + status.Warming.SkipReason
	}
	return line, nil
}
