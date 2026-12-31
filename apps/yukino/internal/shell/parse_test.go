package shell

import (
	"slices"
	"testing"
)

func TestParse(t *testing.T) {
	for _, tc := range []struct {
		input                string
		powershell, complete bool
		commands             [][]string
	}{
		{"echo 'a;b' | cat", false, true, [][]string{{"echo", "a;b"}, {"cat"}}},
		{"Write-Output 'it''s; literal' & Write-Output done", true, true, [][]string{{"Write-Output", "it's; literal"}, {"Write-Output", "done"}}},
		{"echo \"\" # comment", false, true, [][]string{{"echo", ""}}},
		{"echo \"a\\b\" && cat a\\ b", false, true, [][]string{{"echo", "a\\b"}, {"cat", "a b"}}},
		{"echo a\\\r\nb", false, false, [][]string{{"echo", "ab"}}},
		{"A+=x bin", false, false, [][]string{{"A+=x", "bin"}}},
		{"echo \"$name\"", false, false, [][]string{{"echo", "$name"}}},
		{"printf 'unfinished", false, false, [][]string{{"printf", "unfinished"}}},
	} {
		t.Run(tc.input, func(t *testing.T) {
			got := Parse(tc.input, tc.powershell)
			if got.Complete != tc.complete || len(got.Commands) != len(tc.commands) {
				t.Fatal(got)
			}
			for i, want := range tc.commands {
				if !slices.Equal(got.Commands[i].Words, want) {
					t.Fatal(got)
				}
			}
		})
	}
}
