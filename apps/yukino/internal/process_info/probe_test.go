package process_info

import (
	"errors"
	"os"
	"testing"
)

func TestProbeProcessIdentity(t *testing.T) {
	for _, pid := range []int{-1, 0} {
		if _, err := Probe(pid); !errors.Is(err, os.ErrProcessDone) {
			t.Fatal(pid, err)
		}
	}
	id, err := Probe(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	next, err := Probe(os.Getpid())
	if err != nil || id != next {
		t.Fatalf("identity changed: %q -> %q %v", id, next, err)
	}
}
