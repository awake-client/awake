package interop

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func TestDetectApplicationsListsBrunoCollections(t *testing.T) {
	configuration := t.TempDir()
	collections := t.TempDir()
	recent := filepath.Join(collections, "recent")
	listed := filepath.Join(collections, "listed")
	writeFile(t, filepath.Join(recent, "bruno.json"), `{"name": "Recent API"}`)
	writeFile(t, filepath.Join(listed, "bruno.json"), `{"name": "ignored"}`)
	// A workspace keeps its own collections under a relative path.
	team := filepath.Join(collections, "team-workspace")
	writeFile(t, filepath.Join(team, "workspace.yml"), "collections:\n  - name: Shop\n    path: collections/shop\n")
	writeFile(t, filepath.Join(team, "collections", "shop", "opencollection.yml"), "info:\n  name: Shop\n")

	brunoData := filepath.Join(configuration, "bruno")
	writeFile(t, filepath.Join(brunoData, "preferences.json"), `{
		"lastOpenedCollections": ["`+filepath.ToSlash(recent)+`", "`+filepath.ToSlash(listed)+`", "/gone/away"],
		"workspaces": {"lastOpenedWorkspaces": ["`+filepath.ToSlash(team)+`"]}
	}`)
	writeFile(t, filepath.Join(brunoData, "default-workspace", "workspace.yml"),
		"collections:\n  - name: Listed API\n    path: \""+filepath.ToSlash(listed)+"\"\n")

	service := NewService(newFakeWriter(), fakeSource{})
	service.discovery = discoveryLocations{configuration: configuration, applications: map[string][]string{}}

	detected := service.DetectApplications()
	if !detected.Bruno.Installed {
		t.Fatal("expected Bruno to be detected from its data folder")
	}
	if detected.Postman.Installed {
		t.Fatal("did not expect Postman")
	}

	want := []DetectedCollection{
		{Name: "Listed API", Path: listed},
		{Name: "Recent API", Path: recent},
		{Name: "Shop", Path: filepath.Join(team, "collections", "shop")},
	}
	if len(detected.Bruno.Collections) != len(want) {
		t.Fatalf("unexpected collections: %+v", detected.Bruno.Collections)
	}
	for index, collection := range want {
		if detected.Bruno.Collections[index] != collection {
			t.Errorf("collection %d: got %+v, want %+v", index, detected.Bruno.Collections[index], collection)
		}
	}
}

func TestDetectApplicationsFindsAnInstalledApplication(t *testing.T) {
	application := filepath.Join(t.TempDir(), "Postman.app")
	if err := os.MkdirAll(application, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	service := NewService(newFakeWriter(), fakeSource{})
	service.discovery = discoveryLocations{
		configuration: t.TempDir(),
		applications:  map[string][]string{"Postman": {application}},
	}

	detected := service.DetectApplications()
	if !detected.Postman.Installed || detected.Bruno.Installed {
		t.Fatalf("unexpected detection: %+v", detected)
	}
	if detected.Bruno.Collections == nil || detected.Postman.Collections == nil {
		t.Fatal("collections must be empty lists, not null, for the frontend")
	}
}
