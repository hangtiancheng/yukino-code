package storage

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestConcurrentFileLockWaitsAndReleaseIsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state")
	release, err := TryAcquireFileSyncLock(path)
	if err != nil || release == nil {
		t.Fatalf("initial lock unavailable: %v", err)
	}
	acquired := make(chan struct{})
	done := make(chan error, 1)
	go func() { done <- WithFileSyncLock(path, func() error { close(acquired); return nil }) }()
	select {
	case <-acquired:
		t.Fatal("concurrent writer bypassed lock")
	case <-time.After(20 * time.Millisecond):
	}
	if other, err := TryAcquireFileSyncLock(path); err != nil || other != nil {
		if other != nil {
			_ = other()
		}
		t.Fatalf("try-lock bypassed holder: %v", err)
	}
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			if err := release(); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if err := <-done; err != nil {
		t.Fatalf("concurrent writer rejected: %v", err)
	}
	locksMu.Lock()
	defer locksMu.Unlock()
	if locks[path+".lock"] != nil {
		t.Fatal("local lock retained after the final release")
	}
}

func TestStaleLockOwner(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state")
	dir := path + ".lock"
	if err := MkdirPrivateSync(dir); err != nil {
		t.Fatal(err)
	}
	ticket := filepath.Join(dir, fmt.Sprintf("ticket-%016d-%d-old", 1, os.Getpid()))
	old := time.Now().Add(-2 * lockStale)
	write := func(identity string) {
		t.Helper()
		if err := os.WriteFile(ticket, []byte(identity), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(ticket, old, old); err != nil {
			t.Fatal(err)
		}
	}
	write(ownerIdentity())
	if release, err := TryAcquireFileSyncLock(path); err != nil || release != nil {
		t.Fatal("reclaimed a live owner's lock", err)
	}
	if !strings.Contains(ownerIdentity(), ":") {
		t.Skip("process start time unavailable")
	}
	write(fmt.Sprintf("%d:0", os.Getpid()))
	release, err := TryAcquireFileSyncLock(path)
	if err != nil || release == nil {
		t.Fatal("failed to reclaim a recycled PID", err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
}
