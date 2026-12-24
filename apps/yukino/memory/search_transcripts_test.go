package memory

import (
	"encoding/json"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/permissions"
	"github.com/hangtiancheng/yukino-code/apps/yukino/session"
)

func TestScopedTranscriptSearch(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cwd := t.TempDir()
	id := "allowed"
	key := session.SessionFilePath(cwd, id)
	save := func(role, text string) {
		t.Helper()
		if err := session.SaveMessage(cwd, id, session.Message{Role: role, Content: text}); err != nil {
			t.Fatal(err)
		}
	}
	save("system", "keyword")
	leaf, err := session.ActiveLeaf(key)
	if err != nil {
		t.Fatal(err)
	}
	save("user", "你好 Keyword")
	if err := session.SelectLeaf(key, leaf); err != nil {
		t.Fatal(err)
	}
	save("assistant", "keyword in another branch")
	tool := NewSearchTranscriptsTool(cwd, []string{id})
	args := map[string]any{"session_id": id, "query": " KEYWORD "}
	if NewMemoryPermissionChecker(cwd, true).Check(tool, args).Effect != permissions.Allow || NewMemoryPermissionChecker(cwd, false).Check(tool, args).Effect != permissions.Deny {
		t.Fatal("unexpected search permissions")
	}
	res := tool.Execute(t.Context(), args)
	var hits []map[string]string
	if res.IsError || json.Unmarshal([]byte(res.Output), &hits) != nil || len(hits) != 2 || hits[0]["excerpt"] != "你好 Keyword" || hits[1]["role"] != "assistant" || hits[1]["entryId"] == "" {
		t.Fatal(res)
	}
	args["session_id"] = "other"
	if !tool.Execute(t.Context(), args).IsError {
		t.Fatal("scope bypass")
	}
}
