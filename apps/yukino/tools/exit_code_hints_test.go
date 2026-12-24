package tools

import "testing"

func TestExtractLastCommand(t *testing.T) {
	for command, want := range map[string]string{
		"printf a\\|b":                           "printf",
		"echo foo\\;bar":                         "echo",
		"\"/opt/My Tools/git\" diff":             "git",
		"false & echo ok":                        "echo",
		"PREFIX=value git diff | grep changed":   "grep",
		"git diff # a comment with ; separators": "git",
		"$env:VAR=x '/custom/GREP.EXE' item":     "grep",
	} {
		t.Run(command, func(t *testing.T) {
			if got := extractLastCommand(command); got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
		})
	}
}
