package commands

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

func registerSessionCommands(r *Registry) {
	register := func(name string, handler Handler) {
		r.Register(&Command{Name: name, Description: "Session " + name, Type: TypeLocalUI, Handler: handler})
	}
	register("tree", func(ctx *Context) string { return "tree" })
	register("warming", func(ctx *Context) string { return "warming" })
	for _, name := range []string{"tags", "archive", "unarchive"} {
		register(name, func(ctx *Context) string {
			text := strings.TrimSpace(ctx.Args)
			var update session.MetadataUpdate
			var response string
			switch name {
			case "tags":
				var tags []string
				if text == "" {
					metadata, err := session.ReadMetadata(ctx.Cwd, ctx.SessionID)
					if err != nil {
						return err.Error()
					}
					tags = metadata.Tags
				} else {
					tags = []string{}
					if text != "clear" {
						var err error
						tags, err = session.NormalizeTags(strings.Split(text, ","))
						if err != nil {
							return err.Error()
						}
					}
					update.Tags = tags
				}
				response = "Session tags: " + strings.Join(tags, ", ")
				if len(tags) == 0 {
					response += "none"
				}
				if text == "" {
					return response
				}
			default:
				if text != "" {
					return "Usage: /" + name
				}
				archived := name == "archive"
				update.Archived = &archived
				response = fmt.Sprintf("Session %s %sd. Data preserved.", ctx.SessionID, name)
			}
			if err := session.UpdateMetadata(ctx.Cwd, ctx.SessionID, update); err != nil {
				return err.Error()
			}
			return response
		})
	}

	register("name", func(ctx *Context) string {
		text := strings.TrimSpace(ctx.Args)
		if text == "suggest" {
			preview, err := session.PreviewNameSuggestion(ctx.Cwd, ctx.SessionID)
			if err != nil {
				return err.Error()
			}
			if preview == nil {
				return "No local name suggestion is available; existing names are preserved."
			}
			blob, err := json.Marshal(preview)
			if err != nil {
				return err.Error()
			}
			return "Suggested session name: " + preview.Name + "\nAdopt with /name adopt " + string(blob)
		}
		if strings.HasPrefix(text, "adopt ") {
			var preview session.NameSuggestionPreview
			decoder := json.NewDecoder(strings.NewReader(strings.TrimSpace(strings.TrimPrefix(text, "adopt "))))
			decoder.DisallowUnknownFields()
			if decoder.Decode(&preview) != nil {
				return "Usage: /name adopt <preview JSON>"
			}
			applied, err := session.ApplyNameSuggestion(ctx.Cwd, ctx.SessionID, preview)
			if err != nil {
				return err.Error()
			}
			if !applied {
				return "Session changed; reopen the name suggestion."
			}
			return "Session named " + preview.Name
		}
		if err := session.UpdateMetadata(ctx.Cwd, ctx.SessionID, session.MetadataUpdate{Name: &text}); err != nil {
			return err.Error()
		}
		return "Session named " + text
	})

	register("clone", func(ctx *Context) string {
		if strings.TrimSpace(ctx.Args) != "" {
			return "Usage: /clone"
		}
		m, err := session.Open(ctx.Cwd, ctx.SessionID)
		if err != nil {
			return err.Error()
		}
		cloned, err := m.Clone()
		if err != nil {
			return err.Error()
		}
		return fmt.Sprintf("Cloned session %s. Use /resume %s to switch.", cloned.ID, cloned.ID)
	})

	register("fork", func(ctx *Context) string {
		m, err := session.Open(ctx.Cwd, ctx.SessionID)
		if err != nil {
			return err.Error()
		}
		entryID := strings.TrimSpace(ctx.Args)
		if entryID == "" {
			entries := m.Document().Entries
			for i := len(entries) - 1; i >= 0; i-- {
				msg := entries[i].Message
				if msg.Role == "user" && len(msg.ToolResults) == 0 && msg.UserBash == nil {
					entryID = entries[i].EntryID
					break
				}
			}
		}
		if entryID == "" {
			return "No user entry to fork"
		}
		forked, err := m.Fork(entryID)
		if err != nil {
			return err.Error()
		}
		return fmt.Sprintf("Forked session %s. Use /resume %s to switch.", forked.ID, forked.ID)
	})

	register("import", func(ctx *Context) string {
		file := strings.TrimSpace(ctx.Args)
		if file == "" {
			return "Usage: /import <jsonl file>"
		}
		path := sessionFileArg(ctx, file)
		if err := ctx.SessionFiles.read(path); err != nil {
			return err.Error()
		}
		imported, err := session.ImportFile(ctx.Cwd, path)
		if err != nil {
			return err.Error()
		}
		return fmt.Sprintf("Imported session %s. Use /resume %s to switch.", imported.ID, imported.ID)
	})

	register("export", func(ctx *Context) string {
		scope := "active"
		format := "jsonl"
		var fileParts []string
		for _, part := range strings.Fields(ctx.Args) {
			switch part {
			case "--all":
				scope = "tree"
			case "--html":
				format = "html"
			default:
				if strings.HasPrefix(part, "--") {
					return "Usage: /export <file> [--html] [--all]"
				}
				fileParts = append(fileParts, part)
			}
		}
		file := strings.Join(fileParts, " ")
		if file == "" {
			return "Usage: /export <file> [--html] [--all]"
		}
		m, err := session.Open(ctx.Cwd, ctx.SessionID)
		if err != nil {
			return err.Error()
		}
		path := sessionFileArg(ctx, file)
		data, err := m.Export(session.ExportOptions{Scope: scope, Format: format})
		if err != nil {
			return err.Error()
		}
		if err := ctx.SessionFiles.write(path, string(data)); err != nil {
			return err.Error()
		}
		return "Saved export to " + path
	})

	register("maintenance", func(ctx *Context) string {
		text := strings.TrimSpace(ctx.Args)
		if len(text) > 4096 {
			return "Maintenance command is too long"
		}
		action, targetText := "preview", ""
		if space := strings.IndexAny(text, " \t"); space != -1 {
			action, targetText = text[:space], strings.TrimSpace(text[space+1:])
		} else if text != "" {
			action = text
		}
		if action != "preview" && action != "cleanup" && action != "delete" {
			return "Usage: /maintenance [preview|cleanup|delete] [JSON target]"
		}
		target := session.StorageTarget{Cwd: ctx.Cwd, SessionID: ctx.SessionID}
		var confirmation session.MaintenanceConfirmation
		if targetText != "" {
			var payload struct {
				ID        string `json:"id"`
				Cwd       string `json:"cwd"`
				Confirmed bool   `json:"confirmed"`
				PlanID    string `json:"planId"`
			}
			decoder := json.NewDecoder(strings.NewReader(targetText))
			decoder.DisallowUnknownFields()
			if !json.Valid([]byte(targetText)) || decoder.Decode(&payload) != nil {
				return "Invalid maintenance target"
			}
			if payload.ID != "" {
				target.SessionID = payload.ID
			}
			if payload.Cwd != "" {
				target.Cwd = payload.Cwd
			}
			confirmation = session.MaintenanceConfirmation{Confirmed: payload.Confirmed, PlanID: payload.PlanID}
		}
		currentCwd, err := utils.CanonicalPath(ctx.Cwd, 0)
		if err != nil {
			return err.Error()
		}
		targetCwd, err := utils.CanonicalPath(target.Cwd, 0)
		if err != nil {
			return err.Error()
		}
		if action == "delete" && target.SessionID == ctx.SessionID && targetCwd == currentCwd {
			return "Switch away from the current session before deleting it; active runtime storage is protected."
		}
		operation := "cleanup"
		if action == "delete" {
			operation = "delete"
		}
		plan, err := session.PlanMaintenance(target, operation)
		if err != nil {
			return err.Error()
		}
		report := maintenancePreview(plan)
		if action == "preview" {
			return report
		}
		if !confirmation.Confirmed || confirmation.PlanID != plan.PlanID {
			return report + "\n\nRe-run /maintenance " + action + " {\"confirmed\":true,\"planId\":\"" + plan.PlanID + "\"} to execute this exact plan."
		}
		result, err := session.ExecuteMaintenance(target, plan, confirmation)
		if err != nil {
			return err.Error()
		}
		return fmt.Sprintf("%s: %d owned paths / %d bytes removed from session %s.", result.Operation, len(result.DeletedPaths), result.DeletedBytes, result.SessionID)
	})

	register("diagnostics", func(ctx *Context) string {
		includeTranscript := false
		var fileParts []string
		for _, part := range strings.Fields(ctx.Args) {
			if part == "--include-transcript" {
				includeTranscript = true
				continue
			}
			if strings.HasPrefix(part, "--") {
				return "Usage: /diagnostics [file] [--include-transcript]"
			}
			fileParts = append(fileParts, part)
		}
		m, err := session.Open(ctx.Cwd, ctx.SessionID)
		if err != nil {
			return err.Error()
		}
		context := &session.DiagnosticsContext{}
		if ctx.PermissionMode != nil {
			context.PermissionMode = ctx.PermissionMode()
		}
		if ctx.ToolCount != nil {
			context.ToolCount = ctx.ToolCount()
		}
		if ctx.MemoryList != nil {
			context.MemoryEnabled = len(ctx.MemoryList()) > 0
		}
		content, err := session.BuildLocalDiagnostics(m.Document(), session.DiagnosticsOptions{
			IncludeTranscript: includeTranscript,
			Configuration:     map[string]any{"source": "runtime (effective provider; originating file not retained)", "model": ctx.Model},
			Context:           context,
		})
		if err != nil {
			return err.Error()
		}
		file := strings.Join(fileParts, " ")
		if file == "" {
			return content
		}
		path := sessionFileArg(ctx, file)
		question := fmt.Sprintf("Save this redacted local diagnostics preview to %s?\n%s\nNo data is uploaded. Review the preview before saving.", path, content)
		if !ctx.SessionFiles.confirm(question, "save") {
			return "Diagnostics save canceled."
		}
		if err := ctx.SessionFiles.write(path, content); err != nil {
			return err.Error()
		}
		return "Saved diagnostics to " + path
	})
}

func sessionFileArg(ctx *Context, file string) string {
	cwd, err := utils.CanonicalPath(ctx.Cwd, 0)
	if err != nil {
		cwd = ctx.Cwd
	}
	return utils.ResolveToolPath(cwd, file)
}

func maintenancePreview(plan *session.MaintenancePlan) string {
	var bytes int64
	for _, path := range plan.Paths {
		bytes += path.Size
	}
	lines := []string{
		"Session: " + plan.SessionID,
		"Project: " + plan.Cwd,
		fmt.Sprintf("Revision: %d · operation: %s", plan.Revision, plan.Operation),
		fmt.Sprintf("Transcript bytes: %d", plan.TranscriptBytes),
		fmt.Sprintf("Owned paths: %d · %d bytes", len(plan.Paths), bytes),
	}
	for _, path := range plan.Paths {
		sha := "directory"
		if path.SHA256 != nil {
			sha = *path.SHA256
		}
		lines = append(lines, fmt.Sprintf("%s · %d bytes · %s", path.Path, path.Size, sha))
	}
	lines = append(lines, fmt.Sprintf("Referenced artifacts: %d", len(plan.ReferencePreview)))
	for _, reference := range plan.ReferencePreview {
		label := "artifact"
		if reference.Path != nil {
			label = *reference.Path
		} else if reference.ArtifactID != nil {
			label = *reference.ArtifactID
		}
		lines = append(lines, fmt.Sprintf("%s · %s · sessions: %s", label, reference.SHA256, strings.Join(reference.SessionIDs, ", ")))
	}
	lines = append(lines, "Plan: "+plan.PlanID, "Execution rechecks revisions, process leases, ownership and references; no automatic cleanup.")
	report := strings.Join(lines, "\n")
	if len(report) > 512<<10 {
		return "Maintenance preview exceeds the interactive limit; inspect the full plan through the SDK before confirming."
	}
	return report
}
