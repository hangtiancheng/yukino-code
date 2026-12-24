package user_bash

import (
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
	"runtime"
	"strings"
	"testing"
)

func TestUserBash(t *testing.T) {
	for _, c := range []struct {
		text, command string
		exclude, ok   bool
	}{{" ! pwd ", "pwd", false, true}, {" !!  ls ", "ls", true, true}, {"pwd", "", false, false}} {
		cmd, exclude, ok := ParseCommand(c.text)
		if cmd != c.command || exclude != c.exclude || ok != c.ok {
			t.Fatal(c)
		}
	}
	if tail := outputTail("x你好", 5, 4); tail != "好" {
		t.Fatal(tail)
	}
	if tail := outputTail("x\na\nb", 99, 2); tail != "a\nb" {
		t.Fatal(tail)
	}
	if runtime.GOOS != "windows" {
		result := Execute(t.Context(), &tools.BashTool{}, "printf hello", true)
		if result.IsError || !strings.Contains(result.Output, "hello") {
			t.Fatal(result)
		}
	}
}
