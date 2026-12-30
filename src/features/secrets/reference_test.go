package secrets

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testReference = "bitwarden://item-1/password"

type fakeReferenceReader struct {
	values map[string]string
	reads  int
}

func (reader *fakeReferenceReader) ReadReference(reference string) (string, error) {
	reader.reads++
	value, found := reader.values[reference]
	if !found {
		return "", errors.New("item not found")
	}
	return value, nil
}

// createReferenceWorkspace returns a workspace whose apiToken comes from
// reference, and webhookSecret from the keychain.
func createReferenceWorkspace(t *testing.T, reference string) string {
	t.Helper()
	workspaceRoot := createTestWorkspace(t)
	writeTestEnvironment(t, workspaceRoot, "development.yaml",
		"name: Development\nsecretVariables: [apiToken, webhookSecret]\nsecretReferences:\n  apiToken: "+reference+"\n")
	return workspaceRoot
}

func writeTestEnvironment(t *testing.T, workspaceRoot string, fileName string, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(workspaceRoot, "environments", fileName), []byte(content), 0o644); err != nil {
		t.Fatalf("write environment: %v", err)
	}
}

func newReferenceRepository(t *testing.T, reader ReferenceReader) *Repository {
	t.Helper()
	repository := NewRepository(newFakeKeychain())
	approvals := NewReferenceApprovals(filepath.Join(t.TempDir(), "secrets", "references.yaml"))
	repository.ConnectReferences(approvals, map[string]ReferenceReader{"bitwarden": reader})
	return repository
}

func TestValuesReadsAReferenceOnceApproved(t *testing.T) {
	workspaceRoot := createReferenceWorkspace(t, testReference)
	reader := &fakeReferenceReader{values: map[string]string{testReference: "from-vault"}}
	repository := newReferenceRepository(t, reader)
	if err := repository.Set(workspaceRoot, "", "development", "webhookSecret", "from-keychain"); err != nil {
		t.Fatalf("set secret: %v", err)
	}
	names := []string{"apiToken", "webhookSecret"}

	_, err := repository.Values(workspaceRoot, "", "development", names)
	if !errors.Is(err, ErrReferenceNotApproved) || !strings.HasSuffix(err.Error(), "reference not approved: apiToken from "+testReference) {
		t.Fatalf("expected the reference to wait for an approval, got %v", err)
	}
	if reader.reads != 0 {
		t.Error("an unapproved reference must not be read")
	}

	if err := repository.ApproveReferences(workspaceRoot, []ChosenReference{{Reference: testReference}}); err != nil {
		t.Fatalf("approve: %v", err)
	}
	values, err := repository.Values(workspaceRoot, "", "development", names)
	if err != nil {
		t.Fatalf("values: %v", err)
	}
	if values["apiToken"] != "from-vault" || values["webhookSecret"] != "from-keychain" {
		t.Errorf("unexpected values %v", values)
	}
}

func TestApprovalCoversOneReferenceOfOneWorkspaceFolder(t *testing.T) {
	workspaceRoot := createReferenceWorkspace(t, testReference)
	repository := newReferenceRepository(t, &fakeReferenceReader{values: map[string]string{testReference: "from-vault"}})
	if err := repository.ApproveReferences(workspaceRoot, []ChosenReference{{Reference: testReference}}); err != nil {
		t.Fatalf("approve: %v", err)
	}

	// Another folder with the same identifier, as a hostile copy would have.
	copied := createReferenceWorkspace(t, testReference)
	configuration, err := os.ReadFile(filepath.Join(workspaceRoot, "awake.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(copied, "awake.yaml"), configuration, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.Values(copied, "", "development", []string{"apiToken"}); !errors.Is(err, ErrReferenceNotApproved) {
		t.Errorf("expected the copy to need its own approval, got %v", err)
	}

	writeTestEnvironment(t, workspaceRoot, "development.yaml",
		"name: Development\nsecretVariables: [apiToken]\nsecretReferences:\n  apiToken: bitwarden://item-2/password\n")
	if _, err := repository.Values(workspaceRoot, "", "development", []string{"apiToken"}); !errors.Is(err, ErrReferenceNotApproved) {
		t.Errorf("expected a changed reference to need a new approval, got %v", err)
	}
}

func TestReferencesDoNotFallBackToTheKeychain(t *testing.T) {
	workspaceRoot := createTestWorkspace(t)
	repository := newReferenceRepository(t, &fakeReferenceReader{})
	if err := repository.Set(workspaceRoot, "", "development", "apiToken", "old"); err != nil {
		t.Fatalf("set secret: %v", err)
	}
	// A personal reference, kept out of git.
	writeTestEnvironment(t, workspaceRoot, "development.local.yaml", "secretReferences:\n  apiToken: "+testReference+"\n")
	if err := repository.ApproveReferences(workspaceRoot, []ChosenReference{{Reference: testReference}}); err != nil {
		t.Fatalf("approve: %v", err)
	}

	if _, err := repository.Values(workspaceRoot, "", "development", []string{"apiToken"}); err == nil || !strings.Contains(err.Error(), "item not found") {
		t.Errorf("expected the failure of the password manager, got %v", err)
	}
	if err := repository.Set(workspaceRoot, "", "development", "apiToken", "new"); !errors.Is(err, ErrSecretFromReference) {
		t.Errorf("expected ErrSecretFromReference, got %v", err)
	}

	states, err := repository.States(workspaceRoot, "", "development")
	if err != nil {
		t.Fatalf("states: %v", err)
	}
	expected := SecretState{Name: "apiToken", IsSet: true, Reference: testReference, IsApproved: true}
	if states[0] != expected || states[1].Reference != "" {
		t.Errorf("unexpected states %+v", states)
	}
}

func TestValuesRefusesAnUnknownPasswordManager(t *testing.T) {
	reference := "unknown://item/password"
	workspaceRoot := createReferenceWorkspace(t, reference)
	repository := newReferenceRepository(t, &fakeReferenceReader{})
	if err := repository.ApproveReferences(workspaceRoot, []ChosenReference{{Reference: reference}}); err != nil {
		t.Fatalf("approve: %v", err)
	}

	if _, err := repository.Values(workspaceRoot, "", "development", []string{"apiToken"}); !errors.Is(err, ErrUnsupportedReference) {
		t.Errorf("expected ErrUnsupportedReference, got %v", err)
	}
	if err := repository.ApproveReferences(workspaceRoot, []ChosenReference{{Reference: "not a reference"}}); !errors.Is(err, ErrInvalidReference) {
		t.Errorf("expected ErrInvalidReference, got %v", err)
	}
}

func TestApprovalKeepsTheLabelOfAChosenReference(t *testing.T) {
	workspaceRoot := createReferenceWorkspace(t, testReference)
	repository := newReferenceRepository(t, &fakeReferenceReader{})
	label := func() string {
		states, err := repository.States(workspaceRoot, "", "development")
		if err != nil {
			t.Fatal(err)
		}
		for _, state := range states {
			if state.Name == "apiToken" {
				return state.Label
			}
		}
		return ""
	}

	// Approving again without a label, as a failed request offers, keeps it.
	for _, chosen := range []ChosenReference{{Reference: testReference}, {Reference: testReference, Label: "account · Password"}, {Reference: testReference}} {
		if err := repository.ApproveReferences(workspaceRoot, []ChosenReference{chosen}); err != nil {
			t.Fatal(err)
		}
	}
	if label() != "account · Password" {
		t.Errorf("unexpected label %q", label())
	}
}
