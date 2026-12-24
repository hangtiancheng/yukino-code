package llm

import (
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
)

const (
	DiscoveryTimeout          = 5 * time.Second
	MaxModelPages             = 10
	AnthropicAPIVersion       = "2023-06-01"
	ModelDiscoveryFailedError = "Model discovery failed"

	MaxRetries         = 3
	MaxDelay           = 60 * time.Second
	BackoffBaseDelay   = 1 * time.Second
	RateLimitBaseDelay = 5 * time.Second

	DefaultWarmingFrequencyMS = config.DefaultWarmingFrequencyMS
	DefaultWarmingMaxIdleMS   = config.DefaultWarmingMaxIdleMS
	WarmingMaxOutputTokens    = 1
	WarmingAbortTimeoutMS     = 30_000
	TokensPerPriceUnit        = 1_000_000
	lastWarmIdentitiesCap     = 128
)

// Execution purposes mirror runtime/constants.ts EXECUTION_PURPOSES.
const (
	PurposeMain         = "main"
	PurposeSubagent     = "subagent"
	PurposeTeammate     = "teammate"
	PurposeWorkflow     = "workflow"
	PurposeMemory       = "memory"
	PurposeCompaction   = "compaction"
	PurposeCacheWarming = "cache_warming"
)

var globalConfigPathHint = "~/" + storage.YukinoDirName + "/" + config.GlobalConfigFilename

var (
	AnthropicAPIKeyMissingError = "Anthropic API key not found, set ANTHROPIC_API_KEY in " + globalConfigPathHint + ", or via ANTHROPIC_API_KEY env variable."
	OpenAIAPIKeyMissingError    = "OpenAI API key not found, set OPENAI_API_KEY in " + globalConfigPathHint + ", or via OPENAI_API_KEY env variable."
)
