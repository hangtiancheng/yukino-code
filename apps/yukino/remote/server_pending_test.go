package remote

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/agent"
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
