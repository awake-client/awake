package environments

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/awake-client/awake/src/domain"
	"github.com/awake-client/awake/src/shared/variables"
)

func TestListReturnsSharedEnvironmentsSorted(t *testing.T) {
	workspaceRoot := t.TempDir()

	writeEnvironmentFile(t, workspaceRoot, "staging.yaml", "name: Staging\nvariables:\n  baseUrl: https://staging.example.com\n")
	writeEnvironmentFile(t, workspaceRoot, "development.yaml", "name: Development\nvariables:\n  baseUrl: https://development.example.com\n")
	writeEnvironmentFile(t, workspaceRoot, "development.local.yaml", "name: Development\nvariables:\n  pageSize: \"50\"\n")
	writeEnvironmentFile(t, workspaceRoot, "notes.txt", "ignored")

	summaries, err := NewRepository(workspaceRoot).List()
	if err != nil {
		t.Fatalf("list environments: %v", err)
	}

	if len(summaries) != 2 {
		t.Fatalf("expected 2 environments, got %d: %+v", len(summaries), summaries)
	}
	if summaries[0].Name != "Development" || summaries[0].FileName != "development" {
		t.Errorf("unexpected first environment: %+v", summaries[0])
	}
	if !summaries[0].HasLocalOverrides {
		t.Error("expected development to report local overrides")
	}
	if summaries[1].Name != "Staging" || summaries[1].HasLocalOverrides {
		t.Errorf("unexpected second environment: %+v", summaries[1])
	}
}

func TestListReturnsPrivateEnvironments(t *testing.T) {
	workspaceRoot := t.TempDir()

	writeEnvironmentFile(t, workspaceRoot, "development.yaml", "name: Development\n")
	writeEnvironmentFile(t, workspaceRoot, "development.local.yaml", "variables:\n  token: x\n")
	writeEnvironmentFile(t, workspaceRoot, "scratch.local.yaml", "name: Scratch\nvariables:\n  baseUrl: http://localhost:3000\n")

	summaries, err := NewRepository(workspaceRoot).List()
	if err != nil {
		t.Fatalf("list environments: %v", err)
	}

	if len(summaries) != 2 {
		t.Fatalf("expected 2 environments, got %d: %+v", len(summaries), summaries)
	}
	if summaries[0].FileName != "development" || summaries[0].Private {
		t.Errorf("unexpected shared environment: %+v", summaries[0])
	}
	if !summaries[0].HasLocalOverrides {
		t.Error("expected development to report local overrides")
	}
	if summaries[1].FileName != "scratch" || !summaries[1].Private {
		t.Errorf("unexpected private environment: %+v", summaries[1])
	}
	if summaries[1].HasLocalOverrides {
		t.Error("a private environment is not reported as an override")
	}
}

func TestLoadPrivateEnvironment(t *testing.T) {
	workspaceRoot := t.TempDir()
	writeEnvironmentFile(t, workspaceRoot, "scratch.local.yaml", `
name: Scratch
color: green
variables:
  baseUrl: http://localhost:3000
secretVariables:
  - localToken
`)

	resolved, err := NewRepository(workspaceRoot).Load("scratch")
	if err != nil {
		t.Fatalf("load private environment: %v", err)
	}

	if !resolved.Private || resolved.Local == nil {
		t.Fatalf("expected a private environment, got %+v", resolved)
	}
	if resolved.Name != "Scratch" || resolved.Local.Color != "green" {
		t.Errorf("unexpected private environment: %+v", resolved)
	}
	interpolated, err := variables.Interpolate("{{baseUrl}}", resolved.Layers()...)
	if err != nil || interpolated != "http://localhost:3000" {
		t.Errorf("unexpected interpolation %q, %v", interpolated, err)
	}
	if names := resolved.SecretNames(); len(names) != 1 || names[0] != "localToken" {
		t.Errorf("unexpected secret names: %v", names)
	}
}

func TestSavePrivateEnvironmentRemovesTheSharedFile(t *testing.T) {
	workspaceRoot := t.TempDir()
	writeEnvironmentFile(t, workspaceRoot, "staging.yaml", "name: Staging\ncolor: red\nvariables:\n  baseUrl: https://staging.example.com\nsecretVariables:\n  - apiToken\n")
	writeEnvironmentFile(t, workspaceRoot, "staging.local.yaml", "# my machine\nvariables:\n  token: x\n")

	repository := NewRepository(workspaceRoot)
	err := repository.SavePrivate("staging", Environment{
		Name:            "Staging",
		Color:           "blue",
		Variables:       map[string]string{"baseUrl": "https://staging.example.com", "token": "x"},
		SecretVariables: []string{"apiToken"},
	})
	if err != nil {
		t.Fatalf("save private environment: %v", err)
	}

	if _, err := os.Stat(repository.SharedPath("staging")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected the shared file to be removed, got %v", err)
	}
	local, err := os.ReadFile(repository.LocalPath("staging"))
	if err != nil {
		t.Fatalf("read private environment: %v", err)
	}
	if !strings.Contains(string(local), "# my machine") {
		t.Errorf("expected the local comment to survive, got:\n%s", local)
	}

	resolved, err := repository.Load("staging")
	if err != nil {
		t.Fatalf("load private environment: %v", err)
	}
	if !resolved.Private || resolved.Name != "Staging" || resolved.Local.Color != "blue" {
		t.Errorf("unexpected private environment: %+v", resolved)
	}
	if resolved.Local.Variables["token"] != "x" {
		t.Errorf("unexpected variables: %+v", resolved.Local.Variables)
	}
}

func TestSaveSharedEnvironmentLeavesPrivateMode(t *testing.T) {
	workspaceRoot := t.TempDir()
	writeEnvironmentFile(t, workspaceRoot, "scratch.local.yaml", "name: Scratch\nvariables:\n  baseUrl: http://localhost:3000\n")

	repository := NewRepository(workspaceRoot)
	if err := repository.Save("scratch", Environment{
		Name:      "Scratch",
		Variables: map[string]string{"baseUrl": "http://localhost:4000"},
	}); err != nil {
		t.Fatalf("save shared environment: %v", err)
	}

	if _, err := os.Stat(repository.LocalPath("scratch")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected the private file to be removed, got %v", err)
	}
	resolved, err := repository.Load("scratch")
	if err != nil {
		t.Fatalf("load shared environment: %v", err)
	}
	if resolved.Private || resolved.Shared.Variables["baseUrl"] != "http://localhost:4000" {
		t.Errorf("unexpected shared environment: %+v", resolved)
	}
}

func TestClonePrivateEnvironmentStaysPrivate(t *testing.T) {
	workspaceRoot := t.TempDir()
	writeEnvironmentFile(t, workspaceRoot, "scratch.local.yaml", "name: Scratch\nvariables:\n  baseUrl: http://localhost:3000\n")

	repository := NewRepository(workspaceRoot)
	if err := repository.Clone("scratch", "scratch-copy", "Scratch copy"); err != nil {
		t.Fatalf("clone: %v", err)
	}

	if _, err := os.Stat(repository.SharedPath("scratch-copy")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected no shared file for the clone, got %v", err)
	}
	clone, err := repository.Load("scratch-copy")
	if err != nil {
		t.Fatalf("load clone: %v", err)
	}
	if !clone.Private || clone.Name != "Scratch copy" || clone.Local.Variables["baseUrl"] != "http://localhost:3000" {
		t.Errorf("unexpected clone: %+v", clone)
	}
}

func TestRenameAndDeletePrivateEnvironment(t *testing.T) {
	workspaceRoot := t.TempDir()
	writeEnvironmentFile(t, workspaceRoot, "scratch.local.yaml", "name: Scratch\n")

	repository := NewRepository(workspaceRoot)
	if err := repository.Rename("scratch", "sandbox"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	if _, err := repository.Load("scratch"); !errors.Is(err, ErrEnvironmentNotFound) {
		t.Errorf("expected the former file to be gone, got %v", err)
	}
	if resolved, err := repository.Load("sandbox"); err != nil || !resolved.Private {
		t.Errorf("unexpected renamed environment: %+v, %v", resolved, err)
	}

	if err := repository.Delete("sandbox"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := repository.Load("sandbox"); !errors.Is(err, ErrEnvironmentNotFound) {
		t.Errorf("expected the environment to be gone, got %v", err)
	}
}

func TestApplyLocalChangesUpdatesPrivateEnvironment(t *testing.T) {
	workspaceRoot := t.TempDir()
	writeEnvironmentFile(t, workspaceRoot, "scratch.local.yaml", "name: Scratch\ncolor: green\nsecretVariables:\n  - token\nvariables:\n  baseUrl: http://localhost:3000\n")

	repository := NewRepository(workspaceRoot)
	if err := repository.ApplyLocalChanges("scratch", []domain.EnvironmentChange{{Name: "pageSize", Value: "10"}}); err != nil {
		t.Fatalf("apply local changes: %v", err)
	}

	resolved, err := repository.Load("scratch")
	if err != nil {
		t.Fatalf("load private environment: %v", err)
	}
	if !resolved.Private || resolved.Local.Name != "Scratch" || resolved.Local.Color != "green" {
		t.Errorf("unexpected private environment: %+v", resolved)
	}
	if resolved.Local.Variables["pageSize"] != "10" || resolved.Local.Variables["baseUrl"] != "http://localhost:3000" {
		t.Errorf("unexpected variables: %+v", resolved.Local.Variables)
	}
}

func TestLoadMergesLocalOverrides(t *testing.T) {
	workspaceRoot := t.TempDir()

	writeEnvironmentFile(t, workspaceRoot, "development.yaml", `
name: Development
variables:
  baseUrl: https://development.example.com
  pageSize: "20"
secretVariables:
  - apiToken
`)
	writeEnvironmentFile(t, workspaceRoot, "development.local.yaml", `
variables:
  pageSize: "50"
  apiToken: local-token-value
`)

	resolved, err := NewRepository(workspaceRoot).Load("development")
	if err != nil {
		t.Fatalf("load environment: %v", err)
	}

	if resolved.Local == nil {
		t.Fatal("expected local overrides")
	}
	if resolved.Name != "Development" {
		t.Errorf("expected Development, got %q", resolved.Name)
	}

	interpolated, err := variables.Interpolate(
		"{{baseUrl}}?pageSize={{pageSize}}",
		resolved.Layers()...,
	)
	if err != nil {
		t.Fatalf("interpolate: %v", err)
	}
	if interpolated != "https://development.example.com?pageSize=50" {
		t.Errorf("unexpected interpolation %q", interpolated)
	}

	secretNames := resolved.SecretNames()
	if len(secretNames) != 1 || secretNames[0] != "apiToken" {
		t.Errorf("unexpected secret names: %v", secretNames)
	}
}

func TestLoadWithoutLocalOverrides(t *testing.T) {
	workspaceRoot := t.TempDir()
	writeEnvironmentFile(t, workspaceRoot, "development.yaml", "name: Development\n")

	resolved, err := NewRepository(workspaceRoot).Load("development")
	if err != nil {
		t.Fatalf("load environment: %v", err)
	}
	if resolved.Local != nil {
		t.Errorf("expected no local overrides, got %+v", resolved.Local)
	}
}

func TestLoadRejectsUnknownEnvironment(t *testing.T) {
	_, err := NewRepository(t.TempDir()).Load("missing")
	if !errors.Is(err, ErrEnvironmentNotFound) {
		t.Fatalf("expected ErrEnvironmentNotFound, got %v", err)
	}
}

func TestLoadRejectsPathTraversal(t *testing.T) {
	_, err := NewRepository(t.TempDir()).Load("../secrets")
	if !errors.Is(err, ErrInvalidEnvironment) {
		t.Fatalf("expected ErrInvalidEnvironment, got %v", err)
	}
}

func TestLoadRejectsSecretWithPlainValue(t *testing.T) {
	workspaceRoot := t.TempDir()
	writeEnvironmentFile(t, workspaceRoot, "development.yaml", `
name: Development
variables:
  apiToken: leaked-value
secretVariables:
  - apiToken
`)

	_, err := NewRepository(workspaceRoot).Load("development")
	if !errors.Is(err, ErrInvalidEnvironment) {
		t.Fatalf("expected ErrInvalidEnvironment, got %v", err)
	}
}

func TestListReturnsEmptySliceWithoutDirectory(t *testing.T) {
	summaries, err := NewRepository(t.TempDir()).List()
	if err != nil {
		t.Fatalf("list environments: %v", err)
	}
	if len(summaries) != 0 {
		t.Errorf("expected no environments, got %+v", summaries)
	}
}

func writeEnvironmentFile(t *testing.T, workspaceRoot string, fileName string, content string) {
	t.Helper()

	directory := filepath.Join(workspaceRoot, directoryName)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatalf("create environments directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(directory, fileName), []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", fileName, err)
	}
}

func TestSaveWritesEnvironmentAndKeepsTopLevelComments(t *testing.T) {
	workspaceRoot := t.TempDir()
	writeEnvironmentFile(t, workspaceRoot, "development.yaml", "# Shared configuration\nname: Development\nvariables:\n  baseUrl: https://old.example.com\nsecretVariables:\n  - apiToken\n")

	repository := NewRepository(workspaceRoot)
	err := repository.Save("development", Environment{
		Name:      "Development",
		Variables: map[string]string{"baseUrl": "https://new.example.com", "pageSize": "50"},
		SecretVariables: []string{
			"apiToken",
			"webhookSecret",
		},
	})
	if err != nil {
		t.Fatalf("save environment: %v", err)
	}

	content, err := os.ReadFile(filepath.Join(workspaceRoot, directoryName, "development.yaml"))
	if err != nil {
		t.Fatalf("read environment: %v", err)
	}
	if !strings.Contains(string(content), "# Shared configuration") {
		t.Errorf("expected the comment to be preserved, got:\n%s", content)
	}

	loaded, err := repository.Load("development")
	if err != nil {
		t.Fatalf("load saved environment: %v", err)
	}
	if loaded.Shared.Variables["baseUrl"] != "https://new.example.com" {
		t.Errorf("unexpected variables: %+v", loaded.Shared.Variables)
	}
	if loaded.Shared.Variables["pageSize"] != "50" {
		t.Errorf("unexpected variables: %+v", loaded.Shared.Variables)
	}
	if len(loaded.Shared.SecretVariables) != 2 || loaded.Shared.SecretVariables[1] != "webhookSecret" {
		t.Errorf("unexpected secret variables: %+v", loaded.Shared.SecretVariables)
	}
}

func TestSaveRemovesEmptySections(t *testing.T) {
	workspaceRoot := t.TempDir()
	writeEnvironmentFile(t, workspaceRoot, "development.yaml", "name: Development\nvariables:\n  baseUrl: https://example.com\n")

	repository := NewRepository(workspaceRoot)
	if err := repository.Save("development", Environment{Name: "Development"}); err != nil {
		t.Fatalf("save environment: %v", err)
	}

	content, err := os.ReadFile(repository.SharedPath("development"))
	if err != nil {
		t.Fatalf("read environment: %v", err)
	}
	if strings.Contains(string(content), "variables") {
		t.Errorf("expected the empty variables section to be removed, got:\n%s", content)
	}
}

func TestDeleteRemovesSharedAndLocalFiles(t *testing.T) {
	workspaceRoot := t.TempDir()
	writeEnvironmentFile(t, workspaceRoot, "staging.yaml", "name: Staging\n")
	writeEnvironmentFile(t, workspaceRoot, "staging.local.yaml", "variables:\n  token: x\n")
	writeEnvironmentFile(t, workspaceRoot, "production.yaml", "name: Production\n")

	repository := NewRepository(workspaceRoot)
	if err := repository.Delete("staging"); err != nil {
		t.Fatalf("delete environment: %v", err)
	}

	summaries, err := repository.List()
	if err != nil {
		t.Fatalf("list environments: %v", err)
	}
	if len(summaries) != 1 || summaries[0].FileName != "production" {
		t.Fatalf("unexpected environments after delete: %+v", summaries)
	}
	if _, err := os.Stat(repository.LocalPath("staging")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected the local overrides to be removed, got %v", err)
	}
	if err := repository.Delete("staging"); !errors.Is(err, ErrEnvironmentNotFound) {
		t.Fatalf("expected ErrEnvironmentNotFound, got %v", err)
	}
	if err := repository.Delete("../awake"); err == nil {
		t.Fatal("expected an invalid file name to be rejected")
	}
}

func TestSaveKeepsTheEnvironmentColor(t *testing.T) {
	workspaceRoot := t.TempDir()
	repository := NewRepository(workspaceRoot)

	if err := repository.Save("production", Environment{Name: "Production", Color: "red"}); err != nil {
		t.Fatalf("save: %v", err)
	}
	summaries, err := repository.List()
	if err != nil || len(summaries) != 1 || summaries[0].Color != "red" {
		t.Fatalf("expected the color in the summary, got %+v, %v", summaries, err)
	}
	if err := repository.Save("production", Environment{Name: "Production"}); err != nil {
		t.Fatalf("save without color: %v", err)
	}
	content, err := os.ReadFile(repository.SharedPath("production"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(content), "color") {
		t.Errorf("clearing the color must remove the key:\n%s", content)
	}
	if err := repository.Save("production", Environment{Name: "Production", Color: "neon"}); err == nil {
		t.Error("expected an unknown color to be rejected")
	}
}

func TestApplyLocalChangesKeepsSharedFileAndComments(t *testing.T) {
	workspaceRoot := t.TempDir()
	shared := "name: Development\nvariables:\n  baseUrl: https://development.example.com\n"
	writeEnvironmentFile(t, workspaceRoot, "development.yaml", shared)
	writeEnvironmentFile(t, workspaceRoot, "development.local.yaml", "# my machine\nvariables:\n  pageSize: \"50\"\n  stale: x\n")

	repository := NewRepository(workspaceRoot)
	err := repository.ApplyLocalChanges("development", []domain.EnvironmentChange{
		{Name: "token", Value: "abc"},
		{Name: "stale", Removed: true},
	})
	if err != nil {
		t.Fatalf("apply local changes: %v", err)
	}

	resolved, err := repository.Load("development")
	if err != nil {
		t.Fatalf("load environment: %v", err)
	}
	if resolved.Local == nil || resolved.Local.Variables["token"] != "abc" || resolved.Local.Variables["pageSize"] != "50" {
		t.Fatalf("unexpected local overrides: %+v", resolved.Local)
	}
	if _, found := resolved.Local.Variables["stale"]; found {
		t.Error("expected stale to be removed")
	}

	sharedContent, _ := os.ReadFile(repository.SharedPath("development"))
	if string(sharedContent) != shared {
		t.Errorf("shared file changed:\n%s", sharedContent)
	}
	localContent, _ := os.ReadFile(repository.LocalPath("development"))
	if !strings.Contains(string(localContent), "# my machine") {
		t.Errorf("expected the comment to survive:\n%s", localContent)
	}
}

func TestApplyLocalChangesCreatesTheLocalFile(t *testing.T) {
	workspaceRoot := t.TempDir()
	writeEnvironmentFile(t, workspaceRoot, "development.yaml", "name: Development\n")

	repository := NewRepository(workspaceRoot)
	if err := repository.ApplyLocalChanges("development", []domain.EnvironmentChange{{Name: "token", Value: "abc"}}); err != nil {
		t.Fatalf("apply local changes: %v", err)
	}

	resolved, err := repository.Load("development")
	if err != nil {
		t.Fatalf("load environment: %v", err)
	}
	if resolved.Local == nil || resolved.Local.Variables["token"] != "abc" {
		t.Fatalf("unexpected local overrides: %+v", resolved.Local)
	}
}

func TestApplyLocalChangesRejectsInvalidNames(t *testing.T) {
	workspaceRoot := t.TempDir()
	writeEnvironmentFile(t, workspaceRoot, "development.yaml", "name: Development\n")

	err := NewRepository(workspaceRoot).ApplyLocalChanges("development", []domain.EnvironmentChange{{Name: "not valid", Value: "x"}})
	if !errors.Is(err, ErrInvalidEnvironment) {
		t.Fatalf("expected ErrInvalidEnvironment, got %v", err)
	}
}

func TestFileNamesAcceptEveryAlphabet(t *testing.T) {
	for name, valid := range map[string]bool{
		"production": true, "мой-тест": true, "生产": true, "بيئة-الإنتاج": true,
		"Production": false, "../production": false, "a/b": false, "a.b": false, "": false, "-a": false,
	} {
		if err := validateFileName(name); (err == nil) != valid {
			t.Errorf("%q: got %v", name, err)
		}
	}
}

func TestCloneCopiesSharedAndLocalFiles(t *testing.T) {
	workspaceRoot := t.TempDir()
	writeEnvironmentFile(t, workspaceRoot, "production.yaml", "name: Production\ncolor: red\nvariables:\n  baseUrl: https://example.com\nsecretVariables:\n  - apiToken\n")
	writeEnvironmentFile(t, workspaceRoot, "production.local.yaml", "variables:\n  cookies: a=1\n")

	repository := NewRepository(workspaceRoot)
	if err := repository.Clone("production", "production-copy", "Production copy"); err != nil {
		t.Fatalf("clone: %v", err)
	}

	clone, err := repository.Load("production-copy")
	if err != nil {
		t.Fatalf("load clone: %v", err)
	}
	if clone.Name != "Production copy" || clone.Shared.Color != "red" || clone.Shared.Variables["baseUrl"] != "https://example.com" {
		t.Errorf("unexpected clone: %+v", clone.Shared)
	}
	if len(clone.Shared.SecretVariables) != 1 || clone.Local == nil || clone.Local.Variables["cookies"] != "a=1" {
		t.Errorf("unexpected clone details: %+v %+v", clone.Shared, clone.Local)
	}

	if err := repository.Clone("production", "production-copy", "Again"); !errors.Is(err, ErrEnvironmentExists) {
		t.Errorf("expected ErrEnvironmentExists, got %v", err)
	}
}

func TestRenameMovesSharedAndLocalFiles(t *testing.T) {
	workspaceRoot := t.TempDir()
	writeEnvironmentFile(t, workspaceRoot, "base-url.yaml", "name: Production\n")
	writeEnvironmentFile(t, workspaceRoot, "base-url.local.yaml", "variables:\n  cookies: a=1\n")
	writeEnvironmentFile(t, workspaceRoot, "staging.yaml", "name: Staging\n")

	repository := NewRepository(workspaceRoot)
	if err := repository.Rename("base-url", "production"); err != nil {
		t.Fatalf("rename: %v", err)
	}

	renamed, err := repository.Load("production")
	if err != nil {
		t.Fatalf("load renamed environment: %v", err)
	}
	if renamed.Name != "Production" || renamed.Local == nil || renamed.Local.Variables["cookies"] != "a=1" {
		t.Errorf("unexpected renamed environment: %+v %+v", renamed.Shared, renamed.Local)
	}
	if _, err := repository.Load("base-url"); !errors.Is(err, ErrEnvironmentNotFound) {
		t.Errorf("expected the former file to be gone, got %v", err)
	}
	if err := repository.Rename("production", "staging"); !errors.Is(err, ErrEnvironmentExists) {
		t.Errorf("expected ErrEnvironmentExists, got %v", err)
	}
}

func TestSaveLocalVariablesReplacesTheOverrides(t *testing.T) {
	workspaceRoot := t.TempDir()
	writeEnvironmentFile(t, workspaceRoot, "production.yaml", "name: Production\n")
	writeEnvironmentFile(t, workspaceRoot, "production.local.yaml", "# machine\nvariables:\n  cookies: a=1\n  stale: x\n")

	repository := NewRepository(workspaceRoot)
	if err := repository.SaveLocalVariables("production", map[string]string{"cookies": "b=2"}); err != nil {
		t.Fatalf("save local variables: %v", err)
	}

	resolved, err := repository.Load("production")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if resolved.Local == nil || len(resolved.Local.Variables) != 1 || resolved.Local.Variables["cookies"] != "b=2" {
		t.Errorf("unexpected local overrides: %+v", resolved.Local)
	}
	content, _ := os.ReadFile(repository.LocalPath("production"))
	if !strings.Contains(string(content), "# machine") {
		t.Errorf("expected the comment to survive:\n%s", content)
	}

	writeEnvironmentFile(t, workspaceRoot, "staging.yaml", "name: Staging\n")
	if err := repository.SaveLocalVariables("staging", map[string]string{}); err != nil {
		t.Fatalf("save empty local variables: %v", err)
	}
	if _, err := os.Stat(repository.LocalPath("staging")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected no local file for an empty list, got %v", err)
	}
}

func TestValidateScopeAcceptsFolders(t *testing.T) {
	for _, scope := range []string{"collections/billing", "local/scratch", "collections/platform/users"} {
		if err := ValidateScope(scope); err != nil {
			t.Errorf("expected %q to be valid, got %v", scope, err)
		}
	}
	for _, scope := range []string{"", "billing", "collections/", "collections/billing/users/extra", "../secrets"} {
		if err := ValidateScope(scope); err == nil {
			t.Errorf("expected %q to be invalid", scope)
		}
	}
}

func TestScopesOfRequestReturnCollectionAndFolder(t *testing.T) {
	scopes := ScopesOfRequest("collections/billing/invoices/list.yaml")
	if len(scopes) != 3 || scopes[0] != "" || scopes[1] != "collections/billing" || scopes[2] != "collections/billing/invoices" {
		t.Fatalf("unexpected scopes: %v", scopes)
	}
	if got := ScopeOfRequest("collections/billing/invoices/list.yaml"); got != "collections/billing/invoices" {
		t.Fatalf("expected the folder scope, got %q", got)
	}
	if got := ScopeOfRequest("collections/billing/invoices.yaml"); got != "collections/billing" {
		t.Fatalf("expected the collection scope, got %q", got)
	}
}

func TestListAllReturnsEnvironmentsOfFolders(t *testing.T) {
	workspaceRoot := t.TempDir()
	writeFolderEnvironment := func(path string, content string) {
		t.Helper()
		directory := filepath.Join(workspaceRoot, filepath.FromSlash(path))
		if err := os.MkdirAll(directory, 0o755); err != nil {
			t.Fatalf("create folder environments directory: %v", err)
		}
		if err := os.WriteFile(filepath.Join(directory, "development.yaml"), []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
	writeFolderEnvironment("collections/billing/environments", "name: Development\nvariables:\n  baseUrl: https://billing.example.com\n")
	writeFolderEnvironment("collections/billing/users/environments", "name: Development\nvariables:\n  baseUrl: https://users.example.com\n")

	summaries, err := NewService().ListAll(workspaceRoot)
	if err != nil {
		t.Fatalf("list all: %v", err)
	}

	found := map[string]bool{}
	for _, summary := range summaries {
		found[summary.Scope] = true
	}
	if !found["collections/billing"] || !found["collections/billing/users"] {
		t.Fatalf("expected the collection and the folder scopes, got %v", summaries)
	}
}
