package commands

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/hangtiancheng/yukino-code/apps/yukino/agent"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
)

type RetryResult struct {
	Patch                   *config.PreferencesPatch
	Status                  string
	AbortRequested, Aborted bool
}

func RetryCommand(args string, enabled bool, running *agent.Agent) (RetryResult, error) {
	var result RetryResult
	switch strings.TrimSpace(args) {
	case "abort":
		result.AbortRequested = true
		result.Aborted = running != nil && running.AbortRetry()
	case "on", "off":
		enabled = strings.TrimSpace(args) == "on"
		result.Patch = &config.PreferencesPatch{AutoRetry: &enabled}
	case "", "status":
	default:
		return result, errors.New("Usage: /retry [status|on|off|abort]")
	}
	result.Status = "Automatic retry: off"
	if enabled {
		result.Status = "Automatic retry: on"
	}
	return result, nil
}

func PreferenceCommand(name, args string, current config.RuntimePreferences, running *agent.Agent, overrides *config.PreferencesPatch) (config.RuntimePreferences, string, error) {
	args = strings.TrimSpace(args)
	if name == "settings" {
		if args != "" {
			patch, err := config.ParsePreferencesPatch([]byte(args))
			if err != nil {
				return current, "", err
			}
			if err := json.Unmarshal([]byte(args), overrides); err != nil {
				return current, "", err
			}
			current = config.MergePreferences(current, patch)
		}
		data, err := json.MarshalIndent(current, "", "  ")
		return current, string(data), err
	}
	result, err := RetryCommand(args, current.AutoRetry, running)
	if result.Patch != nil {
		overrides.AutoRetry = result.Patch.AutoRetry
	}
	if result.AbortRequested {
		if result.Aborted {
			return current, "Retry cancelled", nil
		}
		return current, "No retry pending", nil
	}
	return config.MergePreferences(current, result.Patch), result.Status, err
}
