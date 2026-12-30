package environments

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func TestSecretReferencesPreferTheLocalFile(t *testing.T) {
	workspaceRoot := t.TempDir()
	writeEnvironmentFile(t, workspaceRoot, "staging.yaml", "name: Staging\nsecretVariables: [token, password, plain]\nsecretReferences:\n  token: bitwarden://shared/password\n  password: bitwarden://shared/other\n  undeclared: bitwarden://x/y\n")
	writeEnvironmentFile(t, workspaceRoot, "staging.local.yaml", "secretReferences:\n  token: bitwarden://mine/password\n")

	resolved, err := NewRepository(workspaceRoot).Load("staging")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	references := resolved.SecretReferences()
	if len(references) != 2 || references["token"] != "bitwarden://mine/password" || references["password"] != "bitwarden://shared/other" {
		t.Errorf("unexpected references %v", references)
	}
}

func TestSaveWritesAndRemovesSecretReferences(t *testing.T) {
	workspaceRoot := t.TempDir()
	writeEnvironmentFile(t, workspaceRoot, "staging.yaml", "# Kept\nname: Staging\n")
	repository := NewRepository(workspaceRoot)
	environment := Environment{
		Name:             "Staging",
		SecretVariables:  []string{"token"},
		SecretReferences: map[string]string{"token": "bitwarden://item/password"},
	}

	save := func() string {
		t.Helper()
		if err := repository.Save("staging", environment); err != nil {
			t.Fatalf("save: %v", err)
		}
		content, err := os.ReadFile(repository.SharedPath("staging"))
		if err != nil {
			t.Fatal(err)
		}
		return string(content)
	}
	if content := save(); !strings.Contains(content, "# Kept") || !strings.Contains(content, "secretReferences:\n  token: bitwarden://item/password") {
		t.Errorf("unexpected content:\n%s", content)
	}
	environment.SecretReferences = nil
	if content := save(); strings.Contains(content, "secretReferences") {
		t.Errorf("expected the references to be removed:\n%s", content)
	}

	for _, reference := range []string{"", "item/password", "bitwarden://", "bitwarden://a b", "bitwarden://a,b"} {
		environment.SecretReferences = map[string]string{"token": reference}
		if err := repository.Save("staging", environment); !errors.Is(err, ErrInvalidEnvironment) {
			t.Errorf("expected %q to be refused, got %v", reference, err)
		}
	}
}
