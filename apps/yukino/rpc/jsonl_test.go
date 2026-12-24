package rpc

import (
	"bytes"
	"io"
	"sync"
	"testing"
)

func BenchmarkFragmentedLine(b *testing.B) {
	piece := bytes.Repeat([]byte{'x'}, 4096)
	var d JsonlDecoder
	for b.Loop() {
		for range 128 {
			d.Push(piece)
		}
		if len(d.Finish()) != 1 {
			b.Fatal("missing line")
		}
	}
}
func TestConcurrentFlush(t *testing.T) {
	w := NewJsonlWriter(io.Discard)
	var wg sync.WaitGroup
	for range 32 {
		wg.Go(func() { _ = w.Write("value") })
	}
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	if err := w.Write("late"); err == nil {
		t.Fatal("write after flush")
	}
}
func TestFragmentedLineLimit(t *testing.T) {
	var d JsonlDecoder
	d.Push(bytes.Repeat([]byte{'x'}, MaxLineBytes))
	d.Push([]byte("\r"))
	if lines := d.Push([]byte("\n")); len(lines) != 1 || len(lines[0]) != MaxLineBytes {
		t.Fatal("split CRLF")
	}
	d.Push(bytes.Repeat([]byte{'x'}, MaxLineBytes+1))
	if lines := d.Push([]byte("bad\nok\n")); len(lines) != 1 || lines[0] != "ok" || d.TakeErrors() != 1 {
		t.Fatal("decoder did not recover")
	}
}
