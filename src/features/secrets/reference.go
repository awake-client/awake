package secrets

import (
	"errors"
	"fmt"
	"strings"

	"github.com/awake-client/awake/src/features/environments"
)

var (
	// ErrReferenceNotApproved is returned for a reference the user has not
	// allowed the workspace to read on this computer.
	ErrReferenceNotApproved = errors.New("secrets: reference not approved")
	// ErrUnsupportedReference is returned for a reference no password manager
	// connected to Awake can read.
	ErrUnsupportedReference = errors.New("secrets: no password manager can read this reference")
	// ErrSecretFromReference is returned when storing a value for a secret
	// that is read from a password manager.
	ErrSecretFromReference = errors.New("secrets: this secret is read from a password manager, change its value there")
)

// ReferenceReader reads a value from a password manager. Implementations
// never log the value.
type ReferenceReader interface {
	// ReadReference returns the value reference, such as
	// bitwarden://<item>/password, points to.
	ReadReference(reference string) (string, error)
}

// ConnectReferences lets the repository read secrets from password managers:
// readers are keyed by the scheme of their references, and approvals says
// which references the user allowed.
func (repository *Repository) ConnectReferences(approvals *ReferenceApprovals, readers map[string]ReferenceReader) {
	repository.approvals = approvals
	repository.readers = readers
}

// readReferences returns the values of the named secrets, which all have a
// reference. Nothing is read unless every reference is approved.
func (repository *Repository) readReferences(workspaceRoot string, context environmentContext, names []string) (map[string]string, error) {
	refused := []string{}
	for _, name := range names {
		approved, _, err := repository.approvalOf(workspaceRoot, context, context.references[name])
		if err != nil {
			return nil, err
		}
		if !approved {
			refused = append(refused, name+" from "+context.references[name])
		}
	}
	if len(refused) > 0 {
		// The interface reads this list to ask for the approval.
		return nil, fmt.Errorf("%w: %s", ErrReferenceNotApproved, strings.Join(refused, ", "))
	}

	values := make(map[string]string, len(names))
	for _, name := range names {
		reference := context.references[name]
		reader, found := repository.readers[environments.ReferenceScheme(reference)]
		if !found {
			return nil, fmt.Errorf("%w: %s from %s", ErrUnsupportedReference, name, reference)
		}
		value, err := reader.ReadReference(reference)
		if err != nil {
			return nil, fmt.Errorf("read the secret %s from %s: %w", name, reference, err)
		}
		values[name] = value
	}
	return values, nil
}

// approvalOf reports whether a reference is approved, and its label.
func (repository *Repository) approvalOf(workspaceRoot string, context environmentContext, reference string) (bool, string, error) {
	if repository.approvals == nil {
		return false, "", nil
	}
	return repository.approvals.Find(workspaceRoot, context.workspaceID, reference)
}
