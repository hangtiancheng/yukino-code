package rpc

import (
	"slices"
	"strings"
	"testing"
)

func TestJSONLUTF8Boundaries(t *testing.T) {
	var decoder JsonlDecoder
	prefix := strings.Repeat("x", MaxLineBytes-len("🌏"))
	decoder.Push([]byte(prefix))
	for _, b := range []byte("🌏") {
		decoder.Push([]byte{b})
	}
	lines := decoder.Push([]byte("\r\nx" + prefix + "🌏\nnext\r\n"))
	if !slices.Equal(lines, []string{prefix + "🌏", "next"}) || decoder.TakeErrors() != 1 || len(decoder.Finish()) != 0 {
		t.Fatal(len(lines))
	}
}
