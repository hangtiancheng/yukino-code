package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/hangtiancheng/yukino-code/apps/yukino/bootstrap"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/images"
	"github.com/hangtiancheng/yukino-code/apps/yukino/prompt"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

const maxInvocationText = 1 << 20

func (m *cliMode) prepareDirectory() error {
	if m.Cwd != "" {
		if err := os.Chdir(m.Cwd); err != nil {
			return err
		}
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	m.Cwd, err = filepath.EvalSymlinks(cwd)
	if err != nil {
		return err
	}
	if m.Print.Config != "" && !filepath.IsAbs(m.Print.Config) {
		m.Print.Config = filepath.Join(m.Cwd, m.Print.Config)
	}
	if m.Continue && m.Kind != "remote" && m.Kind != "a2a" {
		sessions := session.ListSessions(m.Cwd)
		for len(sessions) > 0 && (sessions[0].Archived || sessions[0].Error != "" || sessions[0].MessageCount == 0) {
			sessions = sessions[1:]
		}
		if len(sessions) == 0 {
			return errors.New("No session is available to continue in this directory. Use --cwd to select a project with saved sessions.")
		}
		m.SessionID = sessions[0].ID
		m.Resume = m.SessionID
	}
	return nil
}

func (o printOptions) provider(cfg *config.AppConfig) (*config.ProviderConfig, error) {
	if len(cfg.Providers) == 0 {
		return nil, errors.New("Requested provider is not configured")
	}
	p := config.ResolveDefaultProvider(cfg.Providers, cfg.DefaultProvider)
	if o.Provider != "" {
		p = nil
		for i := range cfg.Providers {
			if cfg.Providers[i].Name == o.Provider {
				p = &cfg.Providers[i]
				break
			}
		}
		if p == nil {
			return nil, errors.New("Requested provider is not configured")
		}
	}
	selected := *p
	if o.Model != "" {
		selected = p.WithModel(o.Model)
	}
	if o.Thinking != "" {
		selected.Thinking = o.Thinking
	}
	selected = config.WithProviderDefaults(selected)
	return &selected, nil
}

func readInvocationText(r io.Reader, stdin bool) (string, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxInvocationText+1))
	if err != nil {
		return "", err
	}
	if stdin && len(data) > maxInvocationText {
		return "", errors.New("Stdin prompt size limit exceeded")
	}
	if len(data) > maxInvocationText || !stdin && bytes.IndexByte(data, 0) >= 0 {
		return "", errors.New("Invocation text must contain bounded UTF-8 text")
	}
	if !utf8.Valid(data) {
		return "", errors.New("The encoded data was not valid for encoding utf-8")
	}
	return strings.TrimPrefix(string(data), "\ufeff"), nil
}

func invocationFile(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() > maxInvocationText {
		return "", errors.New("Invocation text must be a file within the size limit")
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	return readInvocationText(f, false)
}

func (o printOptions) explicitProvider() bool {
	return o.Provider != "" || o.Model != "" || o.Thinking != ""
}

func (o printOptions) invocation() (bootstrap.Invocation, error) {
	out := bootstrap.Invocation{ExplicitProvider: o.explicitProvider(), Name: o.Name, Policy: tools.ToolPolicy{Allow: o.Tools, Exclude: o.ExcludeTools}, Replacement: nonempty(o.SystemPrompt)}
	if o.SystemPromptFile != "" {
		text, err := invocationFile(o.SystemPromptFile)
		if err != nil {
			return bootstrap.Invocation{}, err
		}
		out.Replacement = &text
	}
	if o.AppendSystemPromptFile != "" {
		text, err := invocationFile(o.AppendSystemPromptFile)
		if err != nil {
			return bootstrap.Invocation{}, err
		}
		out.Append = &text
	}
	return out, nil
}

func (o printOptions) systemPrompt(cwd, model string) (string, error) {
	invocation, err := o.invocation()
	if err != nil {
		return "", err
	}
	env := prompt.EnvironmentWithoutGit(cwd)
	env.Model = model
	return invocation.SystemPrompt(env), nil
}

func (m cliMode) input(ctx context.Context, stdin io.Reader) (session.Message, error) {
	text := m.Prompt
	if m.Print.Stdin {
		extra, err := readInvocationText(stdin, true)
		if err != nil {
			return session.Message{}, err
		}
		if text != "" {
			text += "\n"
		}
		text += extra
	}
	if len(m.Print.Attachments) > 20 {
		return session.Message{}, errors.New("Invocation attachment limit exceeded")
	}
	if strings.TrimSpace(text) == "" && len(m.Print.Attachments) == 0 {
		return session.Message{}, errors.New("Prompt is empty")
	}
	size := len(text)
	var blocks []map[string]any
	for _, path := range m.Print.Attachments {
		absolute, err := filepath.Abs(path)
		if err != nil {
			return session.Message{}, err
		}
		if images.IsImagePath(absolute) {
			image, err := images.LoadImageAttachment(ctx, absolute)
			if err != nil {
				return session.Message{}, err
			}
			size += image.ByteLength
			blocks = append(blocks, map[string]any{"type": "image", "source": map[string]any{"type": "base64", "media_type": string(image.MediaType), "data": image.Data}})
		} else {
			value, err := invocationFile(absolute)
			if err != nil {
				return session.Message{}, err
			}
			size += len(value)
			var label bytes.Buffer
			encoder := json.NewEncoder(&label)
			encoder.SetEscapeHTML(false)
			if err := encoder.Encode(path); err != nil {
				return session.Message{}, err
			}
			blocks = append(blocks, map[string]any{"type": "text", "text": "<attachment path=" + strings.TrimSuffix(label.String(), "\n") + ">\n" + value + "\n</attachment>"})
		}
		if size > 8<<20 {
			return session.Message{}, errors.New("Invocation attachment byte limit exceeded")
		}
	}
	return session.Message{Role: "user", Content: text, ContentBlocks: blocks}, nil
}
