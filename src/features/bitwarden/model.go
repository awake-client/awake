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

	commandTimeout = time.Minute
	// appUnlockTimeout leaves time to answer the prompt of the Bitwarden app.
	appUnlockTimeout = 90 * time.Second
)

var (
	// ErrLocked is returned when the vault has to be unlocked first. The
	// interface recognizes its message to ask for it.
	ErrLocked = errors.New("bitwarden: the vault is locked, try again to unlock it")
	// ErrNotInstalled is returned when bw cannot be found.
	ErrNotInstalled = errors.New("bitwarden: the command line client, bw, is not installed")
	// ErrNotLoggedIn is returned when no account is signed in to bw.
	ErrNotLoggedIn = errors.New(`bitwarden: no account is signed in, run "bw login" in a terminal`)
	// ErrAppUnavailable is returned when the Bitwarden app did not unlock the
	// vault.
	ErrAppUnavailable = errors.New("bitwarden: the Bitwarden app did not unlock the vault; open it, unlock it, and check that biometric unlock is on")
	// ErrInvalidReference is returned for a reference with another form than
	// the documented ones.
	ErrInvalidReference = errors.New("bitwarden: a reference is bitwarden://<item id>/ followed by password, username, notes or field/<name>")
	// ErrItemNotFound is returned when the account cannot see the item.
	ErrItemNotFound = errors.New("bitwarden: item not found in this account; synchronize if it is new")
	// ErrFieldNotFound is returned when the item has no such value.
	ErrFieldNotFound = errors.New("bitwarden: the item has no such value")
)

// appUnreachableError is returned when bw cannot talk to the Bitwarden app.
type appUnreachableError struct {
	// minimumVersion is the version of the app bw asks for.
	minimumVersion string
}

func (err appUnreachableError) Error() string {
	return "bitwarden: the Bitwarden app cannot be reached; open it, and check that its version is " + err.minimumVersion + " or newer"
}

// Status tells what the interface can offer.
type Status struct {
	Installed bool
	// Unlocked reports that Awake holds a session; bw may still have ended it.
	Unlocked     bool
	KeepUnlocked KeepUnlocked
	// UnlocksWithApp reports that the Bitwarden app unlocked the vault last.
	UnlocksWithApp bool
}

// ItemSummary describes an item to choose, without its secrets.
type ItemSummary struct {
	ID   string
	Name string
	// Username tells apart the items of the same name.
	Username string
	// Values are the references the item offers.
	Values []ItemValue
}

// ItemValue is a value of an item a reference can point to.
type ItemValue struct {
	Label     string
	Reference string
}

// item holds the parts of a vault item a reference can point to.
type item struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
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

func (content item) summary() ItemSummary {
	summary := ItemSummary{ID: content.ID, Name: content.Name, Username: content.Login.Username, Values: []ItemValue{}}
	prefix := Scheme + "://" + content.ID + "/"
	offer := func(label string, path string, value string) {
		if value != "" {
			summary.Values = append(summary.Values, ItemValue{Label: label, Reference: prefix + path})
		}
	}
	offer("Password", "password", content.Login.Password)
	offer("Username", "username", content.Login.Username)
	offer("Notes", "notes", content.Notes)
	offered := map[string]bool{}
	for _, field := range content.Fields {
		// A reference reads the first field of a name.
		if field.Name != "" && !offered[field.Name] {
			offer(field.Name, customFieldPrefix+escapeFieldName(field.Name), field.Value)
			offered[field.Name] = true
		}
	}
	return summary
}
