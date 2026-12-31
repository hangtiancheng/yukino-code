package rpc

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"time"
)

// JsonlDecoder splits UTF-8 input into newline-delimited lines, tolerating \r,
// dropping blank lines, and discarding any line over MaxLineBytes (counted so
// the server can emit invalid_request per bad line).
type JsonlDecoder struct {
	buffer       []byte
	discarding   bool
	invalidLines int
}

func (d *JsonlDecoder) Push(chunk []byte) []string {
	var lines []string
	for len(chunk) > 0 {
		piece, rest, complete := bytes.Cut(chunk, []byte{'\n'})
		chunk = rest
		if !d.discarding {
			if len(d.buffer)+len(piece) > MaxLineBytes+1 {
				d.discarding = true
			} else {
				d.buffer = append(d.buffer, piece...)
				d.discarding = len(bytes.TrimSuffix(d.buffer, []byte{'\r'})) > MaxLineBytes
			}
		}
		if !complete {
			break
		}
		if d.discarding {
			d.invalidLines++
		} else if len(bytes.TrimSpace(d.buffer)) > 0 {
			lines = append(lines, string(bytes.TrimSuffix(d.buffer, []byte{'\r'})))
		}
		d.discarding = false
		d.buffer = d.buffer[:0]
	}
	return lines
}

func (d *JsonlDecoder) TakeErrors() int {
	n := d.invalidLines
	d.invalidLines = 0
	return n
}

func (d *JsonlDecoder) Finish() []string { return d.Push([]byte("\n")) }

type writeRequest struct {
	line   []byte
	size   int
	result chan error
}

// JsonlWriter serializes writes through a single goroutine, enforcing an
// 8 MiB pending-byte backpressure cap, a per-write drain deadline, and a
// sticky failure after any output error.
type JsonlWriter struct {
	output       io.Writer
	queue        chan writeRequest
	pendingBytes atomic.Int64
	failure      atomic.Value
	done         chan struct{}
	mu           sync.RWMutex
	closed       bool
}

func NewJsonlWriter(output io.Writer) *JsonlWriter {
	w := &JsonlWriter{
		output: output,
		queue:  make(chan writeRequest, 64),
		done:   make(chan struct{}),
	}
	go w.loop()
	return w
}

func (w *JsonlWriter) loop() {
	defer close(w.done)
	for req := range w.queue {
		err := w.writeLine(req.line)
		w.pendingBytes.Add(-int64(req.size))
		if err != nil {
			w.failure.Store(err)
		}
		req.result <- err
	}
}

func (w *JsonlWriter) writeLine(line []byte) error {
	if prior, ok := w.failure.Load().(error); ok && prior != nil {
		return prior
	}
	type outcome struct{ err error }
	ch := make(chan outcome, 1)
	go func() {
		n, err := w.output.Write(line)
		if err == nil && n != len(line) {
			err = io.ErrShortWrite
		}
		ch <- outcome{err}
	}()
	select {
	case out := <-ch:
		return out.err
	case <-time.After(OutputDrainTimeoutMS * time.Millisecond):
		return errors.New("RPC output drain deadline exceeded")
	}
}

func (w *JsonlWriter) Write(message any) error {
	raw, err := json.Marshal(message)
	if err != nil {
		return err
	}
	return w.writeRaw(raw)
}
func (w *JsonlWriter) writeRaw(raw []byte) error {
	line := append(raw, '\n')
	size := len(line)
	if w.pendingBytes.Add(int64(size)) > MaxOutputBytes {
		w.pendingBytes.Add(-int64(size))
		return errors.New("RPC output backpressure limit exceeded")
	}
	req := writeRequest{line: line, size: size, result: make(chan error, 1)}
	w.mu.RLock()
	if w.closed {
		w.mu.RUnlock()
		w.pendingBytes.Add(-int64(size))
		return errors.New("RPC output closed")
	}
	w.queue <- req
	w.mu.RUnlock()
	return <-req.result
}

func (w *JsonlWriter) Flush() error {
	w.mu.Lock()
	if !w.closed {
		w.closed = true
		close(w.queue)
	}
	w.mu.Unlock()
	<-w.done
	if prior, ok := w.failure.Load().(error); ok && prior != nil {
		return prior
	}
	return nil
}
