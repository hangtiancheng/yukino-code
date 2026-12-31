package main

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino"
	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
	"github.com/hangtiancheng/yukino-code/apps/yukino/rpc"
)

func TestRPCProjectTrustBeforeInitialization(t *testing.T) {
	for _, decision := range []string{"once", "persistent", "deny", "disconnect", "cancel"} {
		t.Run(decision, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			cwd, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(cwd, ".yukino")
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("theme: dark\n"), 0600); err != nil {
				t.Fatal(err)
			}
			reader, input := io.Pipe()
			output, writer := io.Pipe()
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			defer input.Close()
			defer output.Close()
			done := make(chan error, 1)
			go func() {
				defer writer.Close()
				done <- serveRPC(yukino.AgentSessionOptions{Cwd: cwd, Signal: ctx, Provider: &config.ProviderConfig{Name: "local", Protocol: "anthropic", Model: "test", APIKey: "test", BaseURL: "http://127.0.0.1:1"}, Tools: map[string]bool{}}, reader, writer)
			}()
			send := func(id, command string, args map[string]any) {
				t.Helper()
				if args == nil {
					args = map[string]any{}
				}
				if err := json.NewEncoder(input).Encode(map[string]any{"version": 1, "type": "request", "commandId": id, "command": command, "args": args}); err != nil {
					t.Fatal(err)
				}
			}
			decoder := json.NewDecoder(output)
			next := func() map[string]any {
				t.Helper()
				var msg map[string]any
				if err := decoder.Decode(&msg); err != nil {
					t.Fatal(err)
				}
				return msg
			}
			interaction := next()
			if interaction["type"] != "interaction" || interaction["kind"] != "project_trust" {
				t.Fatal(interaction)
			}
			payload := interaction["payload"].(map[string]any)
			if payload["cwd"] != cwd || payload["changed"] != false || len(payload["manifest"].([]any)) == 0 || payload["fingerprint"] == nil {
				t.Fatal(payload)
			}
			send("status", "get_state", nil)
			if state := next()["result"].(map[string]any); state["initialized"] != false || state["sessionId"] != interaction["sessionId"] {
				t.Fatal(state)
			}
			send("commands", "get_commands", nil)
			if commands := next()["result"].([]any); len(commands) != len(rpc.Commands) {
				t.Fatal(commands)
			}
			send("queued", "get_model", nil)
			if decision == "disconnect" || decision == "cancel" {
				if decision == "disconnect" {
					input.Close()
				} else {
					cancel()
				}
				select {
				case err := <-done:
					if err == nil {
						t.Fatal("initialized despite disconnection")
					}
				case <-time.After(3 * time.Second):
					t.Fatal("pending session did not shut down")
				}
				return
			}
			reply := map[string]any{"interactionId": interaction["interactionId"], "sessionId": interaction["sessionId"], "response": "invalid"}
			send("invalid", "interaction_response", reply)
			if failed := next(); failed["error"].(map[string]any)["code"] != "stale_interaction" {
				t.Fatal(failed)
			}
			reply["response"] = decision
			send("answer", "interaction_response", reply)
			var initialized, accepted, queued bool
			for range 3 {
				msg := next()
				if msg["type"] == "event" {
					initialized = msg["event"].(map[string]any)["type"] == "initialized" && msg["sessionId"] == interaction["sessionId"]
				} else if msg["commandId"] == "queued" {
					queued = msg["result"].(map[string]any)["model"] == "test"
				} else {
					accepted = msg["commandId"] == "answer" && msg["success"] == true
				}
			}
			if !initialized || !accepted || !queued {
				t.Fatal(initialized, accepted, queued)
			}
			send("replay", "interaction_response", reply)
			if replay := next(); replay["error"].(map[string]any)["code"] != "stale_interaction" {
				t.Fatal(replay)
			}
			send("settings", "get_settings", nil)
			settings := next()["result"].(map[string]any)
			if theme := settings["values"].(map[string]any)["theme"]; (theme == "dark") != (decision != "deny") {
				t.Fatal(theme)
			}
			input.Close()
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		})
	}
}
