package llm

import (
	"context"
	"strings"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/openai/openai-go/option"
)

type samplingKey struct{}

// WithSamplingParams sets request-local OpenAI body fields.
func WithSamplingParams(ctx context.Context, params map[string]any) context.Context {
	return context.WithValue(ctx, samplingKey{}, params)
}

func samplingParams(ctx context.Context) map[string]any {
	params, _ := ctx.Value(samplingKey{}).(map[string]any)
	return params
}

// The SDK treats JSON keys as sjson paths. Sampling keys are literal.
var escapeSamplingKey = strings.NewReplacer("\\", "\\\\", ".", "\\.", "|", "\\|", "#", "\\#", "@", "\\@", "*", "\\*", "?", "\\?")

func openAIRequestOptions(ctx context.Context, cfg *config.ProviderConfig, system string, tools []map[string]any, level string) []option.RequestOption {
	opts := openAICacheOptions(ctx, cfg, system, tools)
	if isCacheWarming(ctx) {
		opts = append(opts, option.WithJSONSet("tool_choice", "none"), option.WithJSONSet("store", false))
	}
	for name, value := range config.ResolveSamplingParams(cfg, level, samplingParams(ctx)) {
		opts = append(opts, option.WithJSONSet(":"+escapeSamplingKey.Replace(name), value))
	}
	if retries, ok := maxRetries(ctx); ok {
		opts = append(opts, option.WithMaxRetries(retries))
	}
	return opts
}
