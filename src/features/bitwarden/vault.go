package bitwarden

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// Vault reads items with bw. The session key and the items read stay in
// memory until the vault is locked, by the user or after IdleTimeout. The
// master password is handed to bw and not kept.
type Vault struct {
	runner commandRunner

	// commands lets one bw run at a time, so items are read once.
	commands sync.Mutex

	state   sync.Mutex
	session string
	items   map[string]item
	idle    *time.Timer
}

// NewVault returns a locked vault.
func NewVault() *Vault {
	return &Vault{runner: systemRunner{}, items: map[string]item{}}
}

// Status reports whether bw is installed and the vault unlocked.
func (vault *Vault) Status() Status {
	return Status{Installed: vault.runner.isInstalled(), Unlocked: vault.currentSession() != ""}
}

// Unlock opens the vault with the master password. bw then ends its former
// session, such as one opened in a terminal.
func (vault *Vault) Unlock(masterPassword string) error {
	return vault.unlock(commandTimeout,
		map[string]string{passwordVariable: masterPassword, noInteraction: "true"},
		"unlock", "--passwordenv", passwordVariable)
}

// UnlockWithApp opens the vault through the Bitwarden app, which asks for
// Touch ID or Windows Hello. bw falls back to asking for the master password,
// which nobody can type there.
func (vault *Vault) UnlockWithApp() error {
	err := vault.unlock(appUnlockTimeout, nil, "unlock")
	if err == nil || errors.Is(err, ErrNotInstalled) || errors.Is(err, ErrNotLoggedIn) {
		return err
	}
	return ErrAppUnavailable
}

func (vault *Vault) unlock(timeout time.Duration, environment map[string]string, arguments ...string) error {
	vault.commands.Lock()
	defer vault.commands.Unlock()

	// The former session ends even if this attempt fails.
	vault.Lock()
	var message struct {
		Raw string `json:"raw"`
	}
	if err := vault.execute(timeout, environment, &message, arguments...); err != nil {
		return err
	}
	if message.Raw == "" {
		return errors.New("bitwarden: bw returned no session")
	}

	vault.state.Lock()
	defer vault.state.Unlock()
	vault.session = message.Raw
	vault.idle = time.AfterFunc(IdleTimeout, vault.Lock)
	return nil
}

// Lock forgets the session and the items read.
func (vault *Vault) Lock() {
	vault.state.Lock()
	defer vault.state.Unlock()

	vault.session = ""
	vault.items = map[string]item{}
	if vault.idle != nil {
		vault.idle.Stop()
		vault.idle = nil
	}
}

// Synchronize downloads the vault, for items changed on another device.
func (vault *Vault) Synchronize() error {
	vault.commands.Lock()
	defer vault.commands.Unlock()

	session := vault.currentSession()
	if session == "" {
		return ErrLocked
	}
	if err := vault.execute(commandTimeout, sessionEnvironment(session), nil, "sync"); err != nil {
		return err
	}
	vault.state.Lock()
	defer vault.state.Unlock()
	vault.items = map[string]item{}
	return nil
}

// ReadReference returns the value a bitwarden:// reference points to.
func (vault *Vault) ReadReference(text string) (string, error) {
	parsed, err := parseReference(text)
	if err != nil {
		return "", err
	}

	vault.commands.Lock()
	defer vault.commands.Unlock()

	session := vault.currentSession()
	if session == "" {
		if !vault.runner.isInstalled() {
			return "", ErrNotInstalled
		}
		return "", ErrLocked
	}
	content, found := vault.useItem(parsed.itemID)
	if !found {
		if err := vault.execute(commandTimeout, sessionEnvironment(session), &content, "get", "item", parsed.itemID); err != nil {
			return "", err
		}
		vault.keepItem(session, parsed.itemID, content)
	}
	return parsed.valueOf(content)
}

func (vault *Vault) currentSession() string {
	vault.state.Lock()
	defer vault.state.Unlock()
	return vault.session
}

// useItem returns an item read before and postpones the idle lock.
func (vault *Vault) useItem(itemID string) (item, bool) {
	vault.state.Lock()
	defer vault.state.Unlock()
	if vault.idle != nil {
		vault.idle.Reset(IdleTimeout)
	}
	content, found := vault.items[itemID]
	return content, found
}

// keepItem remembers an item, unless the vault was locked while it was read.
func (vault *Vault) keepItem(session string, itemID string, content item) {
	vault.state.Lock()
	defer vault.state.Unlock()
	if vault.session == session {
		vault.items[itemID] = content
	}
}

func sessionEnvironment(session string) map[string]string {
	return map[string]string{sessionVariable: session, noInteraction: "true"}
}

// execute runs bw and decodes the data of its response into target, which may
// be nil. Neither the output nor the environment ever goes in an error.
func (vault *Vault) execute(timeout time.Duration, environment map[string]string, target any, arguments ...string) error {
	operationContext, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	output, err := vault.runner.run(operationContext, environment, append(arguments, "--response")...)
	if errors.Is(err, ErrNotInstalled) {
		return err
	}
	if err != nil {
		return fmt.Errorf("bitwarden: run bw %s: %w", arguments[0], err)
	}

	var response struct {
		Success bool            `json:"success"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal([]byte(output), &response); err != nil {
		return fmt.Errorf("bitwarden: bw %s returned an unexpected response", arguments[0])
	}
	if !response.Success {
		return vault.failure(response.Message)
	}
	if target == nil {
		return nil
	}
	if err := json.Unmarshal(response.Data, target); err != nil {
		return fmt.Errorf("bitwarden: bw %s returned unexpected data", arguments[0])
	}
	return nil
}

// failure turns the message of bw into an error the interface can explain.
func (vault *Vault) failure(message string) error {
	switch {
	case strings.Contains(message, "ault is locked"):
		// The session ended outside Awake, for instance with bw lock.
		vault.Lock()
		return ErrLocked
	case strings.Contains(message, "not logged in"), strings.Contains(message, "No active account"):
		vault.Lock()
		return ErrNotLoggedIn
	case strings.HasPrefix(message, "Not found"):
		return ErrItemNotFound
	default:
		return fmt.Errorf("bitwarden: %s", strings.TrimSpace(message))
	}
}
