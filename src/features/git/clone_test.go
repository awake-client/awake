package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCloneCopiesARepository(t *testing.T) {
	source := t.TempDir()
	if err := Init(context.Background(), source, "main"); err != nil {
		t.Fatalf("init: %v", err)
	}
	if err := os.WriteFile(filepath.Join(source, "awake.yaml"), []byte("name: Team\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	client := &Client{workingDirectory: source}
	if _, err := client.run(context.Background(), "-c", "user.name=Test", "-c", "user.email=test@example.com", "add", "."); err != nil {
		t.Fatalf("add: %v", err)
	}
	if _, err := client.run(context.Background(), "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-m", "init"); err != nil {
		t.Fatalf("commit: %v", err)
	}

	destination := filepath.Join(t.TempDir(), "nested", "team")
	if err := NewService().Clone(source, destination); err != nil {
		t.Fatalf("clone: %v", err)
	}
	if _, err := os.Stat(filepath.Join(destination, "awake.yaml")); err != nil {
		t.Fatalf("cloned file missing: %v", err)
	}
}

func TestCloneRefusesAFolderWithFiles(t *testing.T) {
	destination := t.TempDir()
	if err := os.WriteFile(filepath.Join(destination, "notes.txt"), []byte("keep"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	err := NewService().Clone("https://example.com/team.git", destination)
	if !errors.Is(err, ErrCloneDestination) {
		t.Fatalf("expected ErrCloneDestination, got %v", err)
	}
}
