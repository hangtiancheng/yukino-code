package remote

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/agent"
	"github.com/hangtiancheng/yukino-code/apps/yukino/permissions"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

func newPendingServer() *Server {
	return NewServer(nil, nil, nil, "", false, 0, nil, true)
}

func TestPendingPermissionCancelAndNormalization(t *testing.T) {
	s := newPendingServer()
	ch := make(chan agent.PermissionReply, 1)
	ctx, cancel := context.WithCancel(context.Background())
	s.requestPermission(ctx, permissionRequestPayload{ToolName: "Bash", Description: "go test"}, ch)
	if len(s.pendingPerms) != 1 || len(s.pendingPermPayloads) != 1 || len(s.pendingPermTimers) != 1 {
		t.Fatal("request was not registered")
	}
	cancel()
	select {
	case reply := <-ch:
		if reply.Response != agent.PermDeny {
			t.Fatal(reply)
		}
	case <-time.After(time.Second):
		t.Fatal("canceled request did not settle")
	}
	if len(s.pendingPerms) != 0 || len(s.pendingPermPayloads) != 0 || len(s.pendingPermTimers) != 0 {
		t.Fatal("canceled request was not removed")
	}

	noPatterns := make(chan agent.PermissionReply, 1)
	s.requestPermission(context.Background(), permissionRequestPayload{ToolName: "Bash", Description: "go test"}, noPatterns)
	var id string
	for key := range s.pendingPerms {
		id = key
	}
	s.handlePermissionResponse(permResponseData{ID: id, Response: "allowAlways"})
	if reply := <-noPatterns; reply.Response != agent.PermAllow {
		t.Fatal(reply)
	}

	withPatterns := make(chan agent.PermissionReply, 1)
	s.requestPermission(context.Background(), permissionRequestPayload{ToolName: "Bash", Description: "go test", RememberPatterns: []string{"Bash(go test*)"}}, withPatterns)
	for key := range s.pendingPerms {
		id = key
	}
	s.handlePermissionResponse(permResponseData{ID: id, Response: "allowAlways"})
	if reply := <-withPatterns; reply.Response != agent.PermAllowAlways {
		t.Fatal(reply)
	}
	if len(s.pendingPerms) != 0 || len(s.pendingPermPayloads) != 0 || len(s.pendingPermTimers) != 0 {
		t.Fatal("resolved requests were not removed")
	}
}

func TestPendingAskCancelAndResponse(t *testing.T) {
	s := newPendingServer()
	ch := make(chan tools.QuestionResponse, 1)
	ctx, cancel := context.WithCancel(context.Background())
	s.requestAskUser(ctx, ordinaryQuestion, []tools.Question{{Text: "Continue?"}}, ch)
	if len(s.pendingAsks) != 1 || len(s.pendingAskPayloads) != 1 || len(s.pendingAskTimers) != 1 {
		t.Fatal("question was not registered")
	}
	cancel()
	select {
	case reply := <-ch:
		if len(reply.Answers) != 0 {
			t.Fatal(reply)
		}
	case <-time.After(time.Second):
		t.Fatal("canceled question did not settle")
	}

	s.requestAskUser(context.Background(), ordinaryQuestion, []tools.Question{{Text: "Continue?"}}, ch)
	var id string
	for key := range s.pendingAsks {
		id = key
	}
	s.handleAskUserResponse(askUserResponseData{ID: id, Answers: map[string]string{"q": "yes"}})
	if reply := <-ch; reply.Answers["q"] != "yes" {
		t.Fatal(reply)
	}
	if len(s.pendingAsks) != 0 || len(s.pendingAskPayloads) != 0 || len(s.pendingAskTimers) != 0 {
		t.Fatal("resolved question was not removed")
	}
}

func TestCancelActiveRunSettlesPendingRequests(t *testing.T) {
	s := newPendingServer()
	perm := make(chan agent.PermissionReply, 1)
	ask := make(chan tools.QuestionResponse, 1)
	s.requestPermission(context.Background(), permissionRequestPayload{ToolName: "Bash", Description: "go test"}, perm)
	s.requestAskUser(context.Background(), ordinaryQuestion, []tools.Question{{Text: "Continue?"}}, ask)
	s.cancelActiveRun()
	if reply := <-perm; reply.Response != agent.PermDeny {
		t.Fatal(reply)
	}
	if reply := <-ask; len(reply.Answers) != 0 {
		t.Fatal(reply)
	}
	if len(s.pendingPerms) != 0 || len(s.pendingAsks) != 0 {
		t.Fatal("pending requests survived cancellation")
	}
}

func TestInteractionSnapshot(t *testing.T) {
	s := newPendingServer()
	s.planApprovalID = "plan"
	s.pendingPermPayloads["permission"] = permissionRequestPayload{ID: "permission"}
	s.pendingAskPayloads["ask"] = askUserPayload{ID: "ask"}
	frames := s.interactionSnapshot()
	for i, typ := range []string{"plan_approval_request", "permission_request", "ask_user", "interaction_snapshot"} {
		if len(frames) != 4 || frames[i].Type != typ {
			t.Fatal(frames)
		}
	}
	got, err := json.Marshal(frames[3].Data)
	if err != nil || string(got) != `{"pendingIds":["permission","ask"],"planId":"plan"}` {
		t.Fatalf("%s %v", got, err)
	}
	frames = newPendingServer().interactionSnapshot()
	got, err = json.Marshal(frames[0].Data)
	if err != nil || string(got) != `{"pendingIds":[],"planId":null}` {
		t.Fatalf("%s %v", got, err)
	}
}

func TestStrictClientMessages(t *testing.T) {
	for raw, want := range map[string]bool{
		`{"type":"ping","data":{}}`:                                            true,
		`{"type":"ping","data":null}`:                                          false,
		`{"type":"cancel","data":null}`:                                        true,
		`{"type":"cancel","data":{}}`:                                          false,
		`{"type":"unknown","data":{}}`:                                         false,
		`{"type":"user_message","data":{"content":"hello","extra":true}}`:      false,
		`{"type":"user_message","data":{"content":"hello"},"extra":true}`:      false,
		`{"type":"plan_approval_response","data":{"id":"a","choice":"defer"}}`: true,
	} {
		if _, ok := parseClientMessage([]byte(raw)); ok != want {
			t.Fatal(raw, ok)
		}
	}
}

func TestPlanDeferral(t *testing.T) {
	s := newBootstrapServer(t)
	s.planApprovalID = "plan"
	client := dialClient(t, s)
	s.handlePlanApprovalResponse("plan", "defer", "")
	if msg := readJSON(t, client); msg["type"] != "plan_approval_closed" {
		t.Fatal(msg)
	}
	if msg := readJSON(t, client); msg["type"] != "system" || s.hasExitedPlanMode || s.planApprovalID != "" {
		t.Fatal(msg)
	}
}

func TestForegroundPermissionFollowsToolUse(t *testing.T) {
	s := newPendingServer()
	client := dialClient(t, s)
	run := agent.NewRunEvents(s.handleAgentPermission)
	s.agentCh = run.Ch
	run.Ch <- agent.ToolUseEvent{ToolID: "review", ToolName: "Agent"}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	done := make(chan int, 1)
	go func() {
		done <- run.RequestPermission(ctx, tools.PermissionRequest{
			AgentName: "review", Cwd: "/project", ToolName: "ReadFile",
			Args: map[string]any{"file_path": "../file"}, Reason: "Outside workspace",
		})
		run.Close()
	}()
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		s.consumeAgentEvents()
	}()
	if msg := readJSON(t, client); msg["type"] != "tool_use" {
		t.Fatal(msg)
	}
	msg := readJSON(t, client)
	data := msg["data"].(map[string]any)
	if msg["type"] != "permission_request" || data["description"] != "review · /project\nOutside workspace\nFile: ../file" {
		t.Fatal(msg)
	}
	s.handlePermissionResponse(permResponseData{ID: data["id"].(string), Response: "allow"})
	<-drained
	if reply := <-done; reply != int(agent.PermAllow) {
		t.Fatal(reply)
	}
}

func TestCanceledPermissionSkippedWhenDrainingEvents(t *testing.T) {
	s := newPendingServer()
	client := dialClient(t, s)
	ctx, cancel := context.WithCancel(t.Context())
	response := make(chan agent.PermissionReply, 1)
	events := make(chan agent.AgentEvent, 3)
	events <- agent.ToolUseEvent{ToolID: "write", ToolName: "WriteFile"}
	events <- agent.PermissionRequestEvent{Context: ctx, ToolID: "write", ToolName: "WriteFile", ResponseCh: response}
	events <- agent.TurnComplete{Turn: 1}
	close(events)
	cancel()
	s.agentCh = events
	s.consumeAgentEvents()
	for _, want := range []string{"tool_use", "turn_complete"} {
		if msg := readJSON(t, client); msg["type"] != want {
			t.Fatalf("expected %s, got %v", want, msg)
		}
	}
	select {
	case reply := <-response:
		if reply.Response != agent.PermDeny {
			t.Fatal(reply)
		}
	default:
		t.Fatal("canceled request was not denied")
	}
	if len(s.pendingPerms) != 0 || len(s.pendingPermPayloads) != 0 || len(s.pendingPermTimers) != 0 {
		t.Fatal("registered an obsolete permission")
	}
}

func TestPermissionDescriptionUsesPatchTargets(t *testing.T) {
	args := map[string]any{"patch": "--- old.txt\n+++ /dev/null\n@@ -1,1 +0,0 @@\n-old\n", "file_path": "misleading.txt"}
	got := formatPermissionDesc("ApplyPatch", args, permissions.Decision{Reason: "Mode: default"})
	if got != "Mode: default\nDelete old.txt" {
		t.Fatal(got)
	}
}
