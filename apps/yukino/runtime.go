package yukino

import (
	"encoding/json"
	"errors"
	"slices"

	"github.com/hangtiancheng/yukino-code/apps/yukino/agent"
	"github.com/hangtiancheng/yukino-code/apps/yukino/code_mode"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/llm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/rpc"
	"github.com/hangtiancheng/yukino-code/apps/yukino/subagent"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

func retryPayload(e agent.RetryEvent) map[string]any {
	return map[string]any{"reason": e.Reason, "delay": e.Wait.Milliseconds()}
}

func (s *AgentSession) queue(clear bool) []map[string]any {
	s.mu.Lock()
	steering, follow := s.activeAgent.QueuedInputs(clear)
	if clear {
		for _, batch := range [][]agent.SteeringMessage{steering, follow} {
			for _, m := range batch {
				s.inputBytes -= s.inputSizes[m.Input.ID]
				delete(s.inputSizes, m.Input.ID)
			}
		}
	}
	s.mu.Unlock()
	entries := make([]map[string]any, 0, len(steering)+len(follow))
	add := func(messages []agent.SteeringMessage, kind, state string) {
		for _, m := range messages {
			item := map[string]any{"kind": kind, "id": m.Input.ID, "text": m.Text, "state": state}
			if len(m.Attachments) > 0 {
				data, _ := json.Marshal(m.Attachments)
				item["attachments"] = json.RawMessage(data)
			}
			entries = append(entries, item)
		}
	}
	add(steering, "steer", "submitted")
	add(follow, "followUp", "queued")
	return entries
}
func (s *AgentSession) queueChanged() {
	s.publish("queue_changed", map[string]any{"entries": s.queue(false)})
}

func (s *AgentSession) setPreferences(values any, persist bool) (any, error) {
	raw, err := json.Marshal(values)
	if err != nil {
		return nil, err
	}
	patch, err := config.ParsePreferencesPatch(raw)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.IsDisposed() {
		return nil, ErrSessionDisposed
	}
	next := config.MergePreferences(s.preferences, patch)
	changed := s.preferences.CodeMode != next.CodeMode
	if changed && (s.IsBusy() || s.taskMgr.HasRunning()) {
		return nil, ErrSessionBusy
	}
	if persist {
		if _, err := config.SavePreferences(s.configPath, patch); err != nil {
			return nil, err
		}
	}
	if changed && s.allowCodeMode {
		code_mode.Configure(s.registry, next.CodeMode)
		s.activeAgent.Cache.Invalidate("schema_change")
	}
	if err := json.Unmarshal(raw, &s.overrides); err != nil {
		return nil, err
	}
	for i, source := range s.sources {
		if patch.Has(source.Field) {
			s.sources[i].Scope = "override"
		}
	}
	s.preferences = next
	s.activeAgent.SetPreferences(next)
	return nil, nil
}

func modelInfo(p *config.ProviderConfig) map[string]any {
	return map[string]any{"name": p.Name, "protocol": p.Protocol, "model": p.Model, "thinking": p.Thinking, "context_window": config.GetContextWindow(p), "max_output_tokens": config.GetMaxOutputTokens(p)}
}
func cycleIndex(index, n int, args map[string]any) int {
	if args["direction"] == float64(-1) || args["direction"] == -1 {
		if index < 0 {
			return n - 1
		}
		return (index + n - 1) % n
	}
	return (index + 1) % n
}
func (s *AgentSession) modelCommand(command string, args map[string]any) (any, error) {
	if command == "set_model" || command == "cycle_model" {
		return nil, s.changeModel(func() (config.ProviderConfig, error) { return s.requestedModel(command, args) }, nil)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	provider := *s.provider
	providers := s.cfg.Providers
	level := provider.Thinking
	if level == "" {
		level = "off"
	}
	control, _ := s.client.(llm.ThinkingLevelControl)
	if control != nil {
		level = control.GetThinkingLevel()
	}
	switch command {
	case "get_model":
		return modelInfo(&provider), nil
	case "get_thinking":
		return level, nil
	case "get_available_models":
		models := make([]map[string]any, len(providers))
		for i, p := range providers {
			m := modelInfo(&p)
			m["base_url"], m["reasoning"] = p.BaseURL, p.Reasoning
			models[i] = m
		}
		return models, nil
	}
	if s.closing || s.IsDisposed() {
		return nil, ErrSessionDisposed
	}
	if s.IsBusy() || s.taskMgr.HasRunning() {
		return nil, ErrSessionBusy
	}

	next := str(args, "level")
	if command == "cycle_thinking" {
		levels := config.GetSupportedThinkingLevels(&provider)
		if control != nil {
			levels = control.GetSupportedThinkingLevels()
		}
		if len(levels) == 0 {
			return level, nil
		}
		next = levels[cycleIndex(slices.Index(levels, level), len(levels), args)]
	}
	if !config.IsValidThinkingLevel(next) {
		return nil, errors.New("invalid thinking level")
	}
	if control != nil {
		next = control.SetThinkingLevel(next)
	} else {
		next = config.ClampThinkingLevel(&provider, next)
	}
	provider.Thinking = next
	if err := s.captureRuntimeState(&provider, s.client); err != nil {
		if control != nil {
			control.SetThinkingLevel(level)
		}
		return nil, err
	}
	s.provider = &provider
	if tool, ok := s.registry.Get("Agent").(*subagent.AgentTool); ok {
		tool.SetClient(s.client, s.provider)
	}
	s.resetAgent()
	return next, nil
}

func (s *AgentSession) runtimeHandlers() map[string]rpc.Handler {
	handlers := map[string]rpc.Handler{
		"get_settings": func(map[string]any) (any, error) {
			s.mu.Lock()
			defer s.mu.Unlock()
			return map[string]any{"values": s.preferences, "sources": slices.Clone(s.sources)}, nil
		},
		"set_settings": func(args map[string]any) (any, error) {
			return s.setPreferences(args["values"], args["persist"] == true)
		},
		"get_queue_modes": func(map[string]any) (any, error) {
			p := s.agent().Preferences()
			return map[string]any{"steering": p.SteeringMode, "followUp": p.FollowUpMode}, nil
		},
		"set_queue_mode": func(args map[string]any) (any, error) {
			key := "steering_mode"
			if args["kind"] == "follow_up" {
				key = "follow_up_mode"
			}
			return s.setPreferences(map[string]any{key: args["mode"]}, false)
		},
		"get_queue":   func(map[string]any) (any, error) { return s.queue(false), nil },
		"clear_queue": func(map[string]any) (any, error) { entries := s.queue(true); s.queueChanged(); return entries, nil },
		"abort_retry": func(map[string]any) (any, error) { return map[string]bool{"aborted": s.agent().AbortRetry()}, nil },
		"get_retry_state": func(map[string]any) (any, error) {
			s.mu.Lock()
			defer s.mu.Unlock()
			if !s.activeAgent.RetryPending() {
				return nil, nil
			}
			return retryPayload(s.retry), nil
		},
		"get_code_mode": func(map[string]any) (any, error) {
			s.mu.Lock()
			defer s.mu.Unlock()
			return map[string]any{"activeToolCallIds": append([]string{}, s.codeCalls...), "foregroundToolsRunning": tools.HasAnyForegroundTasks(s.registry)}, nil
		},
		"stop_code_mode":    func(map[string]any) (any, error) { return nil, s.Abort() },
		"get_warming_state": func(map[string]any) (any, error) { return s.agent().Cache.GetStatus().Warming, nil },
		"stop_warming":      func(map[string]any) (any, error) { s.agent().Cache.Pause("user_stopped"); return nil, nil },
		"resume_warming":    func(map[string]any) (any, error) { s.agent().Cache.Resume(); return nil, nil },
	}
	for _, key := range []string{"auto_retry", "auto_compaction"} {
		handlers["set_"+key] = func(args map[string]any) (any, error) {
			return s.setPreferences(map[string]any{key: args["enabled"]}, false)
		}
	}
	for _, command := range []string{"get_available_models", "cycle_model", "cycle_thinking", "get_model", "set_model", "get_thinking", "set_thinking"} {
		handlers[command] = func(args map[string]any) (any, error) { return s.modelCommand(command, args) }
	}
	return handlers
}
