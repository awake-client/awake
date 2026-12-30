package secrets

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/awake-client/awake/src/features/environments"
	"github.com/awake-client/awake/src/shared/files"
	"github.com/awake-client/awake/src/shared/yamlcodec"
)

const (
	approvalsFileName      = "references.yaml"
	approvalsFileVersion   = 1
	approvalsDirectoryMode = 0o700
)

// ErrInvalidReference is returned when approving something that is not a
// reference.
var ErrInvalidReference = errors.New("secrets: invalid reference")

// referenceApproval records that the user allowed a workspace to read one
// reference. Environments are shared through git, so a teammate or a cloned
// repository could otherwise read anything in the vault of the user and send
// it anywhere. The folder counts as well as the identifier, which a hostile
// repository could copy from another workspace.
type referenceApproval struct {
	WorkspaceRoot string    `yaml:"workspaceRoot"`
	WorkspaceID   string    `yaml:"workspaceId"`
	Reference     string    `yaml:"reference"`
	Label         string    `yaml:"label,omitempty"`
	ApprovedAt    time.Time `yaml:"approvedAt"`
}

type approvalsFile struct {
	Version   int                 `yaml:"version"`
	Approvals []referenceApproval `yaml:"approvals"`
}

// ReferenceApprovals keeps the approved references in the user configuration
// directory, outside every workspace, so git can never grant one.
type ReferenceApprovals struct {
	path  string
	mutex sync.Mutex
}

// NewReferenceApprovals returns a store reading and writing the file at path.
func NewReferenceApprovals(path string) *ReferenceApprovals {
	return &ReferenceApprovals{path: path}
}

// DefaultApprovalsPath returns the file the store uses outside tests.
func DefaultApprovalsPath() (string, error) {
	configurationDirectory, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("secrets: locate the user configuration directory: %w", err)
	}
	return filepath.Join(configurationDirectory, "awake", "secrets", approvalsFileName), nil
}

// Find reports whether the user allowed the workspace to read exactly this
// reference, and the label they chose it under.
func (store *ReferenceApprovals) Find(workspaceRoot string, workspaceID string, reference string) (bool, string, error) {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	content, err := store.read()
	if err != nil {
		return false, "", err
	}
	approval := content.find(canonicalRoot(workspaceRoot), workspaceID, reference)
	if approval == nil {
		return false, "", nil
	}
	return true, approval.Label, nil
}

// Approve allows the workspace to read the references.
func (store *ReferenceApprovals) Approve(workspaceRoot string, workspaceID string, references []ChosenReference) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	content, err := store.read()
	if err != nil {
		return err
	}
	root := canonicalRoot(workspaceRoot)
	for _, chosen := range references {
		if !environments.IsSecretReference(chosen.Reference) {
			return fmt.Errorf("%w: %q", ErrInvalidReference, chosen.Reference)
		}
		if approval := content.find(root, workspaceID, chosen.Reference); approval != nil {
			if chosen.Label != "" {
				approval.Label = chosen.Label
			}
			continue
		}
		content.Approvals = append(content.Approvals, referenceApproval{
			WorkspaceRoot: root,
			WorkspaceID:   workspaceID,
			Reference:     chosen.Reference,
			Label:         chosen.Label,
			ApprovedAt:    time.Now().UTC().Truncate(time.Second),
		})
	}
	return store.write(content)
}

func (content approvalsFile) find(workspaceRoot string, workspaceID string, reference string) *referenceApproval {
	for index := range content.Approvals {
		approval := &content.Approvals[index]
		if approval.WorkspaceRoot == workspaceRoot && approval.WorkspaceID == workspaceID && approval.Reference == reference {
			return approval
		}
	}
	return nil
}

func (store *ReferenceApprovals) read() (approvalsFile, error) {
	content, err := os.ReadFile(store.path)
	if errors.Is(err, fs.ErrNotExist) {
		return approvalsFile{Version: approvalsFileVersion}, nil
	}
	if err != nil {
		return approvalsFile{}, fmt.Errorf("secrets: read approvals: %w", err)
	}

	var decoded approvalsFile
	if err := yaml.Unmarshal(content, &decoded); err != nil {
		return approvalsFile{}, fmt.Errorf("secrets: read approvals in %s: %w", store.path, err)
	}
	if decoded.Version > approvalsFileVersion {
		return approvalsFile{}, fmt.Errorf("secrets: approvals in %s were written by a newer Awake", store.path)
	}
	decoded.Version = approvalsFileVersion
	return decoded, nil
}

func (store *ReferenceApprovals) write(content approvalsFile) error {
	if err := os.MkdirAll(filepath.Dir(store.path), approvalsDirectoryMode); err != nil {
		return fmt.Errorf("secrets: create the approvals directory: %w", err)
	}
	encoded, err := yamlcodec.EncodeValue(content)
	if err != nil {
		return fmt.Errorf("secrets: encode approvals: %w", err)
	}
	if err := files.WriteAtomically(store.path, encoded); err != nil {
		return fmt.Errorf("secrets: save approvals: %w", err)
	}
	return nil
}

// canonicalRoot gives one spelling to the folder of a workspace, whichever
// symbolic link it was opened through.
func canonicalRoot(workspaceRoot string) string {
	if resolved, err := filepath.EvalSymlinks(workspaceRoot); err == nil {
		workspaceRoot = resolved
	}
	if absolute, err := filepath.Abs(workspaceRoot); err == nil {
		workspaceRoot = absolute
	}
	return filepath.Clean(workspaceRoot)
}
