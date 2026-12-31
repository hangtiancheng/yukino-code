package mcp

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

var oauthCredentialQueryKey = regexp.MustCompile(`(?i)secret|token|password|authorization|cookie`)

func safeAuthorizationURL(u *url.URL) bool {
	if u == nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return false
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "::1" || u.Hostname() == "localhost")) {
		return false
	}
	for key := range u.Query() {
		if oauthCredentialQueryKey.MatchString(key) {
			return false
		}
	}
	return true
}

func safeCallbackURL(u *url.URL) bool {
	return u != nil && u.Hostname() != "" && (u.Scheme == "https" || u.Scheme == "http") && u.User == nil && u.Fragment == ""
}

func loginCommand(ctx context.Context, server string, ask CommandPrompt, login func(context.Context, string, func(string, func(string) error) error) error) string {
	loginCtx, cancel := context.WithTimeout(ctx, MCPOAuthCallbackTTL)
	defer cancel()
	userCancelled := false
	shown := false
	err := login(loginCtx, server, func(authorizationURL string, submit func(callbackURL string) error) error {
		if shown || loginCtx.Err() != nil {
			return errors.New(MCPCommandInvalidOAuth)
		}
		shown = true
		u, err := url.Parse(authorizationURL)
		if err != nil || !safeAuthorizationURL(u) {
			return errors.New(MCPCommandInvalidOAuth)
		}
		question := fmt.Sprintf("Authorize MCP login for %q by opening this URL yourself:\n%s\nWait for the loopback callback, paste the full callback URL via Other, or cancel.", server, u.String())
		answer, err := ask(loginCtx, question, []string{MCPCommandWait, MCPCommandCancel}, true)
		if err != nil {
			userCancelled = true
			cancel()
			return err
		}
		if loginCtx.Err() != nil {
			return loginCtx.Err()
		}
		if answer == MCPCommandWait {
			return nil
		}
		if answer == "" || answer == MCPCommandCancel {
			userCancelled = true
			cancel()
			return errors.New(MCPCommandCancelled)
		}
		callback, err := url.Parse(strings.TrimSpace(answer))
		if err != nil || !safeCallbackURL(callback) {
			return errors.New(MCPCommandInvalidOAuth)
		}
		if err := submit(callback.String()); err != nil {
			return errors.New(MCPCommandInvalidOAuth)
		}
		return nil
	})
	if err != nil || loginCtx.Err() != nil {
		switch {
		case userCancelled || errors.Is(err, context.Canceled) && ctx.Err() == nil:
			return MCPCommandCancelled
		case errors.Is(loginCtx.Err(), context.DeadlineExceeded):
			return MCPCommandInvalidOAuth
		case ctx.Err() != nil:
			return MCPCommandCancelled
		default:
			return MCPCommandFailed
		}
	}
	return fmt.Sprintf("MCP login completed for %q.", server)
}
