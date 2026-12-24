package tools

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/hangtiancheng/yukino-code/apps/yukino/internal/shell"
)

var envAssignment = regexp.MustCompile(`^(?:\$env:)?[a-zA-Z_][a-zA-Z0-9_]*=`)

func extractLastCommand(command string) string {
	parts := shell.Parse(command, false).Commands
	if len(parts) == 0 {
		return ""
	}
	for _, word := range parts[len(parts)-1].Words {
		if !envAssignment.MatchString(word) {
			return strings.TrimSuffix(strings.ToLower(shell.Base(word)), ".exe")
		}
	}
	return ""
}

var exitCodeHints = map[string]map[int]string{
	"grep": {1: "no matches found", 2: "error while searching"}, "rg": {1: "no matches found", 2: "error while searching"}, "findstr": {1: "no matches found", 2: "error while searching"},
	"diff": {1: "files differ", 2: "trouble reading files"}, "cmp": {1: "files differ", 2: "trouble reading files"}, "test": {1: "condition is false", 2: "expression error"}, "[": {1: "condition is false", 2: "expression error"}, "expr": {1: "expression is null or zero", 2: "syntax error"}, "find": {1: "partial success — some inputs could not be processed"}, "robocopy": {1: "success — files copied", 2: "success — extra files or directories detected", 4: "success — mismatched files detected", 8: "some files failed to copy", 16: "serious error — no files copied"},
}
var genericExitCodeHints = map[int]string{126: "command found but not executable", 127: "command not found", 129: "terminated by SIGHUP", 130: "terminated by SIGINT (Ctrl+C)", 137: "killed by SIGKILL (often OOM)", 141: "downstream consumer exited early (SIGPIPE)", 143: "terminated by SIGTERM"}

func exitCodeHint(command string, code int) string {
	if hint := exitCodeHints[extractLastCommand(command)][code]; hint != "" {
		return hint
	}
	if hint := genericExitCodeHints[code]; hint != "" {
		return hint
	}
	if code >= 129 && code <= 159 {
		return fmt.Sprintf("terminated by signal %d", code-128)
	}
	return ""
}
