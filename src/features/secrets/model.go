// Package secrets stores environment secret values in the operating system
// keychain. Secret names live in YAML; values never touch the workspace.
package secrets

import "errors"

var (
	// ErrSecretNotDeclared is returned when a name is not listed in the
	// environment secretVariables.
	ErrSecretNotDeclared = errors.New("secrets: variable is not declared as a secret")
	// ErrInvalidSecretName is returned for a malformed variable name.
	ErrInvalidSecretName = errors.New("secrets: invalid secret name")
)

// Keychain is the storage backend. It is an interface so tests can replace the
// operating system keychain with an in-memory map.
type Keychain interface {
	// Get returns the stored value and whether it exists.
	Get(service string, account string) (string, bool, error)
	// Set stores or replaces a value.
	Set(service string, account string, value string) error
	// Delete removes a value.
	Delete(service string, account string) error
}

// SecretState reports where the value of one declared secret comes from.
type SecretState struct {
	Name string
	// IsSet reports a value stored in the keychain.
	IsSet bool
	// Reference tells where a password manager keeps the value, which is then
	// used instead of the one in the keychain. It is empty for the others.
	Reference string
	// Label names what Reference points to, such as "api account · Password",
	// when the reference was chosen on this computer.
	Label string
	// IsApproved reports whether the user allowed this workspace to read
	// Reference.
	IsApproved bool
}

// ChosenReference is a reference the user allows the workspace to read.
type ChosenReference struct {
	Reference string
	// Label names what it points to; it may be empty.
	Label string
}
