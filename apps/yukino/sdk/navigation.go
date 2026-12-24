package sdk

import (
	"encoding/json"
	"errors"

	"github.com/hangtiancheng/yukino-code/apps/yukino/code_mode"
	"github.com/hangtiancheng/yukino-code/apps/yukino/rpc"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

func (s *Session) checkDestination(cwd string) error {
	if cwd == "" || cwd == s.cwd {
		return nil
	}
	dest, err := utils.CanonicalPath(cwd, 0)
	if err != nil {
		return err
	}
	current, err := utils.CanonicalPath(s.cwd, 0)
	if err != nil {
		return err
	}
	if current != dest {
		return errors.New("destination must be the current project")
	}
	return nil
}
func (s *Session) activate(m *session.Manager) (any, error) {
	saved, err := code_mode.LoadForResume(s.cwd, m.ID, s.persist)
	if err != nil {
		return nil, err
	}
	restore, err := s.prepareRuntime(session.LatestRuntimeState(saved))
	if err != nil {
		return nil, err
	}
	replay, err := session.RebuildFromSession(saved, false)
	if err != nil {
		return nil, err
	}
	return s.replaceSession(m.ID, replay, restore)
}
func (s *Session) restore(args map[string]any) (any, error) {
	if !s.persist {
		return nil, errors.New("session is not persistent")
	}
	cwd := str(args, "cwd")
	if cwd == "" {
		cwd = s.cwd
	}
	m, err := session.Open(cwd, str(args, "sessionId"))
	if err != nil {
		return nil, err
	}
	opts := session.RestorationOptions{Copy: args["copy"] == true, Destination: str(args, "destination")}
	if err := s.checkDestination(opts.Destination); err != nil {
		return nil, err
	}
	if confirmation, ok := args["copy"].(map[string]any); ok {
		data, err := json.Marshal(confirmation)
		if err != nil {
			return nil, err
		}
		if err = json.Unmarshal(data, &opts.Confirmation); err != nil {
			return nil, err
		}
	}
	prepared, err := session.PrepareRestoration(m, s.cwd, opts)
	if err != nil {
		return nil, err
	}
	m, err = session.RestoreCopy(prepared)
	if err != nil {
		return nil, err
	}
	return s.activate(m)
}
func (s *Session) importSession(cwd, data string) (any, error) {
	if !s.persist {
		return nil, errors.New("session is not persistent")
	}
	if err := s.checkDestination(cwd); err != nil {
		return nil, err
	}
	m, err := session.Import(s.cwd, data)
	if err != nil {
		return nil, err
	}
	return s.activate(m)
}
func (s *Session) sessionHandlers() map[string]rpc.Handler {
	handlers := map[string]rpc.Handler{
		"new_session": func(args map[string]any) (any, error) {
			if err := s.checkDestination(str(args, "cwd")); err != nil {
				return nil, err
			}
			if persist, ok := args["persist"].(bool); ok && persist != s.persist {
				return nil, errors.New("cannot change session persistence")
			}
			if err := s.refreshProject(false); err != nil {
				return nil, err
			}
			return s.replaceSession(session.NewID(), nil, runtimeRestore{})
		},
		"switch_session": s.restore,
		"resume_session": s.restore,
		"import_session": func(args map[string]any) (any, error) { return s.importSession(str(args, "cwd"), str(args, "data")) },
		"compact":        s.compact,
		"bash":           s.bash,
		"reload":         func(map[string]any) (any, error) { return nil, s.refreshProject(true) },
	}
	for _, command := range []string{"get_entries", "get_tree", "label", "navigate", "fork", "clone", "export_session"} {
		handlers[command] = func(args map[string]any) (any, error) {
			if !s.persist {
				if command == "get_entries" || command == "get_tree" {
					return []any{}, nil
				}
				return nil, errors.New("session is not persistent")
			}
			m, err := session.Open(s.cwd, s.SessionID())
			if err != nil {
				return nil, err
			}
			entry := str(args, "entryId")
			switch command {
			case "get_entries", "get_tree":
				return documentEntries(m.Document(), command == "get_tree"), nil
			case "label":
				var label *string
				if text, ok := args["label"].(string); ok {
					label = &text
				}
				return nil, session.SetLabel(s.cwd, m.ID, entry, label, m.Revision())
			case "navigate":
				plan, err := session.PrepareBranchSummary(m, entry)
				if err != nil {
					return nil, err
				}
				restore, err := s.prepareRuntime(plan.TargetState)
				if err != nil {
					return nil, err
				}
				var summary string
				description, requested := args["summary"].(string)
				if requested {
					summary, err = session.GenerateBranchSummary(s.runContext, plan, s.client, session.BranchSummaryOptions{Description: description})
					if err != nil {
						return nil, err
					}
				}
				if err = s.runContext.Err(); err != nil {
					return nil, err
				}
				if err = m.CommitNavigation(plan, summary, description); err != nil {
					return nil, err
				}
				saved, err := code_mode.LoadForResume(s.cwd, m.ID, s.persist)
				if err != nil {
					return nil, err
				}
				replay, err := session.RebuildFromSession(saved, false)
				if err != nil {
					return nil, err
				}
				if _, err = s.replaceSession(m.ID, replay, restore); err != nil {
					return nil, err
				}
				result := map[string]string{}
				if plan.Navigation.Input != "" {
					result["input"] = plan.Navigation.Input
				}
				return result, nil
			case "export_session":
				data, err := m.Export(session.ExportOptions{Scope: str(args, "scope"), Format: str(args, "format"), Redact: args["redact"] != false})
				return string(data), err
			case "fork":
				m, err = m.Fork(entry)
			case "clone":
				m, err = m.Clone()
			}
			if err != nil {
				return nil, err
			}
			return s.activate(m)
		}
	}
	return handlers
}

type wireNode struct {
	Entry    map[string]any `json:"entry"`
	Label    string         `json:"label,omitempty"`
	Children []*wireNode    `json:"children"`
}

func documentEntries(doc *session.Document, tree bool) any {
	entries := make([]map[string]any, 0, len(doc.Entries))
	nodes := make(map[string]*wireNode)
	roots := []*wireNode{}
	for _, raw := range doc.Records {
		if raw["type"] != "message" {
			continue
		}
		if !tree {
			entries = append(entries, raw)
			continue
		}
		id := str(raw, "entryId")
		node := &wireNode{Entry: raw, Label: doc.Labels[id], Children: []*wireNode{}}
		nodes[id] = node
		if parent := nodes[str(raw, "parentId")]; parent != nil {
			parent.Children = append(parent.Children, node)
		} else {
			roots = append(roots, node)
		}
	}
	if tree {
		return roots
	}
	return entries
}
