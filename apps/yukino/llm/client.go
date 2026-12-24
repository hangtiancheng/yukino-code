package llm

import (
	"context"
	"fmt"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/conversation"
	"github.com/hangtiancheng/yukino-code/apps/yukino/telemetry"
)

type Client interface {
	Stream(ctx context.Context, conv *conversation.Manager, tools []map[string]any) (<-chan StreamEvent, <-chan error)
	SetSystemPrompt(prompt string)
}

type MaxTokensSetter interface {
	SetMaxOutputTokens(tokens int)
}

// ThinkingLevelControl is the runtime control of the effective logical
// thinking level.
type ThinkingLevelControl interface {
	// SetThinkingLevel applies the level and returns the effective one, which
	// may be clamped by the provider.
	SetThinkingLevel(level string) string
	GetThinkingLevel() string
	GetSupportedThinkingLevels() []string
}

type OutputBudget struct {
	MaxOutputTokens int
	// Planning allowance for the provider-native reasoning effort.
	ThinkingTokens int
}

type OutputBudgetProvider interface {
	GetOutputBudget() OutputBudget
}

func NewClient(cfg *config.ProviderConfig, systemPrompt string) (Client, error) {
	var client Client
	var err error
	switch cfg.Protocol {
	case "anthropic":
		client, err = newAnthropicClient(cfg, systemPrompt)
	case "openai":
		client, err = newOpenAIClient(cfg, systemPrompt)
	case "openai-compat":
		client, err = newOpenAICompatClient(cfg, systemPrompt)
	default:
		return nil, fmt.Errorf("unknown protocol: %s", cfg.Protocol)
	}
	if err != nil {
		return nil, err
	}
	return telemetry.RegisterLlmClient(client, telemetry.LlmMetadata{Model: cfg.Model, Protocol: cfg.Protocol}), nil
}

type maxOutputKey struct{}

func WithMaxOutputTokens(ctx context.Context, tokens int) context.Context {
	return context.WithValue(ctx, maxOutputKey{}, tokens)
}
func maxOutputTokens(ctx context.Context, fallback int) int {
	if tokens, ok := ctx.Value(maxOutputKey{}).(int); ok && tokens > 0 {
		return tokens
	}
	return fallback
}

type answerReserveKey struct{}

// WithAnswerReserveTokens reserves answer tokens out of the max-output budget
// when the provider computes a thinking budget (StreamOptions
// answerReserveTokens in the reference).
func WithAnswerReserveTokens(ctx context.Context, tokens int) context.Context {
	return context.WithValue(ctx, answerReserveKey{}, tokens)
}
func answerReserveTokens(ctx context.Context) int {
	if tokens, ok := ctx.Value(answerReserveKey{}).(int); ok && tokens > 0 {
		return tokens
	}
	return 0
}

type maxRetriesKey struct{}

// WithMaxRetries overrides the provider SDK's per-request retry count
// (StreamOptions.maxRetries in the reference). Goal-summarizing turns use 0 to
// avoid retry delays.
func WithMaxRetries(ctx context.Context, retries int) context.Context {
	return context.WithValue(ctx, maxRetriesKey{}, retries)
}
func maxRetries(ctx context.Context) (int, bool) {
	retries, ok := ctx.Value(maxRetriesKey{}).(int)
	return retries, ok
}

// CacheWarmingCapable is the optional client capability mirroring
// LLMClient.supportsCacheWarming.
type CacheWarmingCapable interface {
	SupportsCacheWarming() bool
}

func ClientSupportsCacheWarming(client Client) bool {
	capable, ok := client.(CacheWarmingCapable)
	return ok && capable.SupportsCacheWarming()
}

// ExecutionScope mirrors runtime/context.ts ExecutionScope.
type ExecutionScope struct{ SessionID string }

// ExecutionContext mirrors runtime/context.ts ExecutionContext; it travels
// through context.Context instead of AsyncLocalStorage.
type ExecutionContext struct {
	SessionID   string
	RunID       string
	ParentRunID string
	AgentID     string
	Purpose     string
	Scope       ExecutionScope
}

type executionContextKey struct{}

func WithExecutionContext(ctx context.Context, execution ExecutionContext) context.Context {
	return context.WithValue(ctx, executionContextKey{}, execution)
}

func ExecutionContextFrom(ctx context.Context) *ExecutionContext {
	if execution, ok := ctx.Value(executionContextKey{}).(ExecutionContext); ok {
		return &execution
	}
	return nil
}

type warmingKey struct{}

// WithCacheWarming marks a replay stream so the request tracker ignores it.
func WithCacheWarming(ctx context.Context) context.Context {
	return context.WithValue(ctx, warmingKey{}, true)
}

func isCacheWarming(ctx context.Context) bool {
	warming, _ := ctx.Value(warmingKey{}).(bool)
	return warming
}

type systemPromptKey struct{}

// WithSystemPrompt overrides the client's system prompt for one request
// (StreamOptions.systemPrompt in the reference).
func WithSystemPrompt(ctx context.Context, prompt string) context.Context {
	return context.WithValue(ctx, systemPromptKey{}, prompt)
}

func systemPromptFrom(ctx context.Context, fallback string) string {
	if prompt, ok := ctx.Value(systemPromptKey{}).(string); ok {
		return prompt
	}
	return fallback
}

type cacheIdentityKey struct{}

// WithCacheIdentity pins an explicit cache identity for one request
// (StreamOptions.cacheIdentity in the reference).
func WithCacheIdentity(ctx context.Context, identity string) context.Context {
	return context.WithValue(ctx, cacheIdentityKey{}, identity)
}
