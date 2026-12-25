package watcher

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/fsnotify/fsnotify"
)

func TestWatcherDetectsGoFileChanges(t *testing.T) {
	tmpDir := t.TempDir()

	w, err := New(WithDebounce(50 * time.Millisecond))
	if err != nil {
		t.Fatalf("new watcher: %v", err)
	}
	defer func() { _ = w.Close() }()

	if err := w.WatchDir(tmpDir); err != nil {
		t.Fatalf("watch dir: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	events := w.Events(ctx)

	// Create a .go file to trigger an event
	goFile := filepath.Join(tmpDir, "test.go")
	if err := os.WriteFile(goFile, []byte("package main"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	select {
	case <-events:
		// Success - event received
	case <-ctx.Done():
		t.Fatal("timeout waiting for file change event")
	}
}

func TestWatcherIgnoresNonGoFiles(t *testing.T) {
	tmpDir := t.TempDir()

	w, err := New(WithDebounce(50 * time.Millisecond))
	if err != nil {
		t.Fatalf("new watcher: %v", err)
	}
	defer func() { _ = w.Close() }()

	if err := w.WatchDir(tmpDir); err != nil {
		t.Fatalf("watch dir: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	events := w.Events(ctx)

	// Create a non-.go file - should not trigger
	txtFile := filepath.Join(tmpDir, "test.txt")
	if err := os.WriteFile(txtFile, []byte("hello"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	select {
	case <-events:
		t.Fatal("should not receive event for non-.go file")
	case <-ctx.Done():
		// Expected - no event received
	}
}

func TestWatcherWithCustomExtensions(t *testing.T) {
	tmpDir := t.TempDir()

	w, err := New(
		WithDebounce(50*time.Millisecond),
		WithExtensions(".go", ".mod"),
	)
	if err != nil {
		t.Fatalf("new watcher: %v", err)
	}
	defer func() { _ = w.Close() }()

	if err := w.WatchDir(tmpDir); err != nil {
		t.Fatalf("watch dir: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	events := w.Events(ctx)

	// Create a .mod file - should trigger with custom extensions
	modFile := filepath.Join(tmpDir, "go.mod")
	if err := os.WriteFile(modFile, []byte("module test"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	select {
	case <-events:
		// Success - event received
	case <-ctx.Done():
		t.Fatal("timeout waiting for .mod file change event")
	}
}

func TestWatcherSkipsHiddenDirs(t *testing.T) {
	tmpDir := t.TempDir()

	// Create a hidden directory
	hiddenDir := filepath.Join(tmpDir, ".hidden")
	if err := os.MkdirAll(hiddenDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	w, err := New(WithDebounce(50 * time.Millisecond))
	if err != nil {
		t.Fatalf("new watcher: %v", err)
	}
	defer func() { _ = w.Close() }()

	if err := w.WatchDir(tmpDir); err != nil {
		t.Fatalf("watch dir: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	events := w.Events(ctx)

	// Create a .go file in hidden dir - should not trigger
	goFile := filepath.Join(hiddenDir, "test.go")
	if err := os.WriteFile(goFile, []byte("package hidden"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	select {
	case <-events:
		t.Fatal("should not receive event for file in hidden directory")
	case <-ctx.Done():
		// Expected - no event received
	}
}

// A burst whose events are each less than the debounce apart is one event, and
// a change after a quiet period is a new one. The clock is synctest's: on a
// slow machine real file events can lie further apart than any debounce, and
// are then rightly two.
func TestWatcherDebounces(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const debounce = 200 * time.Millisecond
		files := &fsnotify.Watcher{Events: make(chan fsnotify.Event), Errors: make(chan error)}
		w := &Watcher{watcher: files, debounce: debounce, extensions: []string{".go"}}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		events := w.Events(ctx)

		received := func() bool {
			synctest.Wait()
			select {
			case <-events:
				return true
			default:
				return false
			}
		}
		change := func() { files.Events <- fsnotify.Event{Name: "test.go", Op: fsnotify.Write} }

		for range 5 {
			change()
			time.Sleep(debounce - time.Millisecond)
			if received() {
				t.Fatal("event before the burst was over")
			}
		}
		time.Sleep(time.Millisecond)
		if !received() {
			t.Fatal("no event after the burst")
		}
		time.Sleep(10 * debounce)
		if received() {
			t.Fatal("a second event for one burst")
		}

		change()
		time.Sleep(debounce)
		if !received() {
			t.Fatal("no event for a change after a quiet period")
		}
	})
}

func TestHasRelevantExtension(t *testing.T) {
	w := &Watcher{extensions: []string{".go", ".mod"}}

	tests := []struct {
		path string
		want bool
	}{
		{"main.go", true},
		{"go.mod", true},
		{"README.md", false},
		{"test.txt", false},
	}

	for _, tt := range tests {
		if got := w.hasRelevantExtension(tt.path); got != tt.want {
			t.Errorf("hasRelevantExtension(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
}
