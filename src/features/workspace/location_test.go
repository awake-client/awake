package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSuggestLocationUsesDocumentsAndSkipsUsedFolders(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, "Documents", "Awake", "my-apis"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(home, "Documents", "Awake", "my-apis", "file"), nil, 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	got := suggestLocation(home, "My APIs")
	want := filepath.Join(home, "Documents", "Awake", "my-apis-2")
	if got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestSuggestLocationWithoutDocuments(t *testing.T) {
	home := t.TempDir()

	if got, want := suggestLocation(home, "  "), filepath.Join(home, "Awake", "workspace"); got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestOpenOrCreateCreatesInAFolderWithoutWorkspace(t *testing.T) {
	root := t.TempDir()
	service := NewService()

	created, err := service.OpenOrCreate(root, CreateOptions{Name: "Team", Mode: ModeTeam})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	opened, err := service.OpenOrCreate(root, CreateOptions{Name: "Other", Mode: ModeTeam})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if opened.ID != created.ID || opened.Name != "Team" {
		t.Fatalf("expected the existing workspace, got %+v", opened)
	}
}
