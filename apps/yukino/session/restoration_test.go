package session

import (
	"strings"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

func TestPrepareRestorationCrossProjectRules(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	sourceCwd := t.TempDir()
	currentCwd := t.TempDir()
	id := "restore-src"
	if err := SaveMessage(sourceCwd, id, Message{Role: "user", Content: "hello", Timestamp: 1}); err != nil {
		t.Fatal(err)
	}
	source, err := Open(sourceCwd, id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PrepareRestoration(source, currentCwd, RestorationOptions{}); err == nil || !strings.Contains(err.Error(), "explicit destination") {
		t.Fatalf("cross-project without destination should fail: %v", err)
	}
	if _, err := PrepareRestoration(source, currentCwd, RestorationOptions{Destination: currentCwd}); err == nil || !strings.Contains(err.Error(), "explicit copy") {
		t.Fatalf("cross-project without copy should fail: %v", err)
	}
	prepared, err := PrepareRestoration(source, currentCwd, RestorationOptions{Destination: currentCwd, Copy: true})
	if err != nil {
		t.Fatal(err)
	}
	canonical, _ := utils.CanonicalPath(currentCwd, 0)
	if !prepared.Copy || prepared.Destination != canonical {
		t.Fatalf("bad prepared restoration: %+v", prepared)
	}
	if err := prepared.AssertCurrent(); err != nil {
		t.Fatal(err)
	}
}

func TestPrepareRestorationSameProject(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	cwd := t.TempDir()
	id := "same-project"
	if err := SaveMessage(cwd, id, Message{Role: "user", Content: "hello", Timestamp: 1}); err != nil {
		t.Fatal(err)
	}
	source, err := Open(cwd, id)
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := PrepareRestoration(source, cwd, RestorationOptions{})
	if err != nil || prepared.Copy || prepared.Destination != source.Cwd {
		t.Fatalf("same-project restoration should not copy: %+v (%v)", prepared, err)
	}
}

func TestRestoreCopyPublishesNewIdentity(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	sourceCwd := t.TempDir()
	destCwd := t.TempDir()
	id := "copy-src"
	if err := SaveMessage(sourceCwd, id, Message{Role: "user", Content: "hello", Timestamp: 1}); err != nil {
		t.Fatal(err)
	}
	if err := SaveMessage(sourceCwd, id, Message{Role: "assistant", Content: "world", Timestamp: 2}); err != nil {
		t.Fatal(err)
	}
	source, err := Open(sourceCwd, id)
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := PrepareRestoration(source, destCwd, RestorationOptions{Destination: destCwd, Copy: true})
	if err != nil {
		t.Fatal(err)
	}
	restored, err := RestoreCopy(prepared)
	if err != nil {
		t.Fatal(err)
	}
	if restored.ID == id {
		t.Fatal("copy reused the source identity")
	}
	messages, err := LoadSession(destCwd, restored.ID)
	if err != nil || len(messages) != 2 || messages[0].Content != "hello" || messages[1].Content != "world" {
		t.Fatalf("copied transcript mismatch: %+v (%v)", messages, err)
	}
	for _, msg := range messages {
		if !msg.Historical {
			t.Fatal("copied messages not historical")
		}
	}
	if original, err := LoadSession(sourceCwd, id); err != nil || len(original) != 2 {
		t.Fatalf("source not preserved: %+v (%v)", original, err)
	}
}

func TestStaleCopyConfirmationRejected(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defer storage.CloseDatabase()
	sourceCwd := t.TempDir()
	destCwd := t.TempDir()
	id := "stale-src"
	if err := SaveMessage(sourceCwd, id, Message{Role: "user", Content: "hello", Timestamp: 1}); err != nil {
		t.Fatal(err)
	}
	source, err := Open(sourceCwd, id)
	if err != nil {
		t.Fatal(err)
	}
	inspection, err := InspectRestoration(source, destCwd)
	if err != nil || inspection.CopyConfirmation == nil {
		t.Fatalf("bad inspection: %+v (%v)", inspection, err)
	}
	stale := *inspection.CopyConfirmation
	if err := SaveMessage(sourceCwd, id, Message{Role: "assistant", Content: "changed", Timestamp: 2}); err != nil {
		t.Fatal(err)
	}
	if _, err := PrepareRestoration(source, destCwd, RestorationOptions{Destination: destCwd, Copy: true, Confirmation: &stale}); err == nil || !strings.Contains(err.Error(), "Stale session copy confirmation") {
		t.Fatalf("stale confirmation should be rejected: %v", err)
	}
	prepared, err := PrepareRestoration(source, destCwd, RestorationOptions{Destination: destCwd, Copy: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveMessage(sourceCwd, id, Message{Role: "user", Content: "again", Timestamp: 3}); err != nil {
		t.Fatal(err)
	}
	if err := prepared.AssertCurrent(); err == nil {
		t.Fatal("AssertCurrent did not detect the source revision change")
	}
}
