package create_app

import (
	"strings"
	"testing"
)

func TestShellFallsBackToToolInputHTML(t *testing.T) {
	const fallback = `readString(params._meta, "html") || readString(params.structuredContent, "html") || inputHtml`
	if !strings.Contains(strings.Join(strings.Fields(shellHTML), " "), fallback) {
		t.Fatal("shell must keep tool-input HTML when the host omits result meta")
	}
}
