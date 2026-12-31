package mcp

import (
	"encoding/json"
	"errors"
	"maps"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/project"
)

func PrepareRuntimeServer(raw map[string]any) (config.MCPServerConfig, error) {
	cfg, err := config.ParseMCPServerConfig(raw)
	if err != nil {
		return cfg, err
	}
	cfg.Runtime = true
	cfg.InheritEnv = new(false)
	if cfg.Enabled != nil && !*cfg.Enabled {
		return cfg, nil
	}
	for _, v := range cfg.Env {
		if envRefRe.MatchString(v) {
			return cfg, errors.New("MCP registration cannot inherit or nest credential references")
		}
	}
	env := project.SafeChildEnv()
	maps.Copy(env, cfg.Env)
	cfg, err = ExpandMCPServerConfigEnvironment(cfg, env)
	if err != nil {
		return cfg, err
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		return cfg, err
	}
	if envRefRe.Match(data) {
		return cfg, errors.New("MCP registration cannot inherit or nest credential references")
	}
	if cfg.Command != "" {
		cfg.Env = env
	}
	return cfg, nil
}
