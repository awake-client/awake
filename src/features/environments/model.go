// Package environments reads environment files and resolves the variables used
// in requests.
package environments

import (
	"errors"
	"regexp"
	"strings"

	"github.com/awake-client/awake/src/domain"
)

const (
	directoryName = "environments"
	// The two roots holding collections, shared through git or private.
	sharedCollectionsRoot  = "collections"
	privateCollectionsRoot = "local"
	fileExtension          = ".yaml"
	localSuffix            = ".local" + fileExtension
)

var (
	// ErrEnvironmentNotFound is returned when the shared environment file does
	// not exist.
	ErrEnvironmentNotFound = errors.New("environments: environment not found")
	// ErrInvalidEnvironment is returned when an environment file is malformed.
	ErrInvalidEnvironment = errors.New("environments: invalid environment")
	// ErrInvalidScope is returned for a scope that is not a collection path.
	ErrInvalidScope = errors.New("environments: invalid scope")
	// ErrEnvironmentExists is returned when a clone would replace an existing
	// environment.
	ErrEnvironmentExists = errors.New("environments: environment already exists")
)

var (
	fileNamePattern   = regexp.MustCompile(`^[\p{Ll}\p{Lo}\p{Lm}\p{N}][\p{Ll}\p{Lo}\p{Lm}\p{M}\p{N}_-]*$`)
	variableNameRegex = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	// A reference holds no space nor comma, so a list of them stays readable.
	referencePattern = regexp.MustCompile(`^[a-z][a-z0-9-]*://[^\s,]+$`)
)

// Environment mirrors an environments/<name>.yaml file.
type Environment struct {
	Name            string            `yaml:"name"`
	Variables       map[string]string `yaml:"variables,omitempty"`
	SecretVariables []string          `yaml:"secretVariables,omitempty"`
	// SecretReferences tells, by secret name, where a password manager keeps
	// the value, such as bitwarden://<item>/password. A secret without a
	// reference is kept in the keychain.
	SecretReferences map[string]string `yaml:"secretReferences,omitempty"`
	// Color names one of the colors listed in domain.Colors.
	Color string `yaml:"color,omitempty"`
}

// Summary describes an environment listed in the interface.
type Summary struct {
	Name              string
	FileName          string
	HasLocalOverrides bool
	// Private reports an environment whose only file is local and git
	// ignored, with no shared counterpart.
	Private bool
	Color   string
}

// ResolvedEnvironment combines a shared environment with its local overrides.
// A private environment has no shared file: its contents are in Local and
// Shared stays empty.
type ResolvedEnvironment struct {
	Name    string
	Shared  Environment
	Local   *Environment
	Private bool
}

// Environment returns the contents of the environment: the shared one, or
// the local file of a private environment.
func (environment ResolvedEnvironment) Environment() Environment {
	if environment.Private && environment.Local != nil {
		return *environment.Local
	}
	return environment.Shared
}

// Layers returns the variable maps in increasing precedence order.
func (environment ResolvedEnvironment) Layers() []map[string]string {
	layers := []map[string]string{environment.Shared.Variables}
	if environment.Local != nil {
		layers = append(layers, environment.Local.Variables)
	}
	return layers
}

// SecretNames returns the secret variable names declared by both the shared
// environment and its local overrides.
func (environment ResolvedEnvironment) SecretNames() []string {
	seen := make(map[string]bool)
	names := make([]string, 0)

	appendNames := func(environment Environment) {
		for _, name := range environment.SecretVariables {
			if !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
	}

	appendNames(environment.Shared)
	if environment.Local != nil {
		appendNames(*environment.Local)
	}

	return names
}

// SecretReferences returns the references of the declared secrets. The local
// overrides win, so a secret can come from a personal vault.
func (environment ResolvedEnvironment) SecretReferences() map[string]string {
	references := map[string]string{}
	for _, name := range environment.SecretNames() {
		if reference, found := environment.Shared.SecretReferences[name]; found {
			references[name] = reference
		}
		if environment.Local == nil {
			continue
		}
		if reference, found := environment.Local.SecretReferences[name]; found {
			references[name] = reference
		}
	}
	return references
}

func (environment Environment) validate() error {
	if strings.TrimSpace(environment.Name) == "" || !domain.IsColor(environment.Color) {
		return ErrInvalidEnvironment
	}

	for name := range environment.Variables {
		if !variableNameRegex.MatchString(name) {
			return ErrInvalidEnvironment
		}
	}

	seen := make(map[string]bool)
	for _, name := range environment.SecretVariables {
		if !variableNameRegex.MatchString(name) || seen[name] {
			return ErrInvalidEnvironment
		}
		if _, exposed := environment.Variables[name]; exposed {
			return ErrInvalidEnvironment
		}
		seen[name] = true
	}

	for name, reference := range environment.SecretReferences {
		if !variableNameRegex.MatchString(name) || !IsSecretReference(reference) {
			return ErrInvalidEnvironment
		}
	}

	return nil
}

func validateFileName(name string) error {
	if !fileNamePattern.MatchString(name) {
		return ErrInvalidEnvironment
	}
	return nil
}

// IsVariableName reports whether name is a valid variable identifier.
func IsVariableName(name string) bool {
	return variableNameRegex.MatchString(name)
}

// IsSecretReference reports whether text has the form of a reference to a
// password manager, whether or not Awake can read it.
func IsSecretReference(text string) bool {
	return referencePattern.MatchString(text)
}

// ReferenceScheme returns the part of a reference that names its password
// manager, such as bitwarden.
func ReferenceScheme(reference string) string {
	scheme, _, _ := strings.Cut(reference, "://")
	return scheme
}
