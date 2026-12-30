// Package bitwarden reads secrets from a Bitwarden vault with bw, the official
// command line client, which the user installs and signs in to.
package bitwarden

import (
	"errors"
	"time"
)

const (
	// Scheme starts the references this package reads, such as
	// bitwarden://<item id>/password.
	Scheme = "bitwarden"

	// IdleTimeout is how long the vault stays unlocked without being read.
	IdleTimeout = 15 * time.Minute

	commandTimeout = time.Minute
	// appUnlockTimeout leaves time to answer the prompt of the Bitwarden app.
	appUnlockTimeout = 90 * time.Second
)

var (
	// ErrLocked is returned when the vault has to be unlocked first. The
	// interface recognizes its message to ask for it.
	ErrLocked = errors.New("bitwarden: the vault is locked, unlock it in Settings")
	// ErrNotInstalled is returned when bw cannot be found.
	ErrNotInstalled = errors.New("bitwarden: the command line client, bw, is not installed")
	// ErrNotLoggedIn is returned when no account is signed in to bw.
	ErrNotLoggedIn = errors.New(`bitwarden: no account is signed in, run "bw login" in a terminal`)
	// ErrAppUnavailable is returned when the Bitwarden app did not unlock the
	// vault.
	ErrAppUnavailable = errors.New("bitwarden: the Bitwarden app did not unlock the vault; open it, turn on biometric unlock, or use the master password")
	// ErrInvalidReference is returned for a reference with another form than
	// the documented ones.
	ErrInvalidReference = errors.New("bitwarden: a reference is bitwarden://<item id>/ followed by password, username, notes or field/<name>")
	// ErrItemNotFound is returned when the account cannot see the item.
	ErrItemNotFound = errors.New("bitwarden: item not found in this account; synchronize if it is new")
	// ErrFieldNotFound is returned when the item has no such value.
	ErrFieldNotFound = errors.New("bitwarden: the item has no such value")
)

// Status tells what the interface can offer.
type Status struct {
	Installed bool
	// Unlocked reports that Awake holds a session; bw may still have ended it.
	Unlocked bool
}

// item holds the parts of a vault item a reference can point to.
type item struct {
	Login struct {
		Username string `json:"username"`
		Password string `json:"password"`
	} `json:"login"`
	Notes  string `json:"notes"`
	Fields []struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	} `json:"fields"`
}
