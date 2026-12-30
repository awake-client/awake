package bitwarden

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	keychainService = "awake-bitwarden"
	keychainAccount = "session"
)

// Keychain stores the session key when the user chose to stay unlocked after
// a restart.
type Keychain interface {
	Get(service string, account string) (string, bool, error)
	Set(service string, account string, value string) error
	Delete(service string, account string) error
}

// Vault reads items with bw. The session key and the items read stay in
// memory until the vault is locked, by the user or after the duration they
// chose. The master password is handed to bw and not kept.
type Vault struct {
	runner       commandRunner
	keychain     Keychain
	settingsPath string

	// commands lets one bw run at a time, so items are read once.
	commands sync.Mutex

	state    sync.Mutex
	settings settings
	session  string
	items    map[string]item
	idle     *time.Timer
}

// NewVault returns a vault whose settings are in the file at settingsPath.
func NewVault(settingsPath string, keychain Keychain) *Vault {
	return newVault(systemRunner{}, settingsPath, keychain)
}

func newVault(runner commandRunner, settingsPath string, keychain Keychain) *Vault {
	return &Vault{
		runner:       runner,
		keychain:     keychain,
		settingsPath: settingsPath,
		settings:     readSettings(settingsPath),
		items:        map[string]item{},
	}
}

// Status reports whether bw is installed, the vault unlocked, and the choices
// of the user.
func (vault *Vault) Status() Status {
	installed := vault.runner.isInstalled()
	session := vault.currentSession()

	vault.state.Lock()
	defer vault.state.Unlock()
	return Status{
		Installed:      installed,
		Unlocked:       session != "",
		KeepUnlocked:   vault.settings.KeepUnlocked,
		UnlocksWithApp: vault.settings.UnlocksWithApp,
	}
}

// SetKeepUnlocked changes how long the vault stays unlocked, from now on.
func (vault *Vault) SetKeepUnlocked(keep KeepUnlocked) error {
	if !keep.isValid() {
		return ErrInvalidKeepUnlocked
	}
	// Reads a session the former choice left in the keychain.
	session := vault.currentSession()

	vault.state.Lock()
	defer vault.state.Unlock()
	changed := vault.settings
	changed.KeepUnlocked = keep
	if err := writeSettings(vault.settingsPath, changed); err != nil {
		return err
	}
	former := vault.settings.KeepUnlocked
	vault.settings = changed

	if keep == KeepForOneUse {
		// Locking needs the former choice, to clean the keychain.
		return vault.forget(former)
	}
	if former == KeepAfterRestart && keep != KeepAfterRestart {
		if err := vault.keychain.Delete(keychainService, keychainAccount); err != nil {
			return fmt.Errorf("bitwarden: remove the session from the keychain: %w", err)
		}
	}
	if session != "" {
		return vault.hold(session)
	}
	return nil
}

// Unlock opens the vault with the master password. bw then ends its former
// session, such as one opened in a terminal.
func (vault *Vault) Unlock(operationContext context.Context, masterPassword string) error {
	return vault.unlock(operationContext, commandTimeout, false,
		map[string]string{passwordVariable: masterPassword, noInteraction: "true"},
		"unlock", "--passwordenv", passwordVariable)
}

// UnlockWithApp opens the vault through the Bitwarden app, which asks for
// Touch ID or Windows Hello. bw falls back to asking for the master password,
// which nobody can type there.
func (vault *Vault) UnlockWithApp(operationContext context.Context) error {
	err := vault.unlock(operationContext, appUnlockTimeout, true,
		// The reason of a failure is only in the log of bw.
		map[string]string{debugLog: "true", structuredOutput: "true"}, "unlock")
	var unreachable appUnreachableError
	switch {
	case err == nil, errors.Is(err, ErrNotInstalled), errors.Is(err, ErrNotLoggedIn),
		errors.Is(err, context.Canceled), errors.As(err, &unreachable):
		return err
	default:
		return ErrAppUnavailable
	}
}

func (vault *Vault) unlock(operationContext context.Context, timeout time.Duration, withApp bool, environment map[string]string, arguments ...string) error {
	vault.commands.Lock()
	defer vault.commands.Unlock()

	// The former session ends even if this attempt fails.
	if err := vault.Lock(); err != nil {
		return err
	}
	var message struct {
		Raw string `json:"raw"`
	}
	if err := vault.execute(operationContext, timeout, environment, &message, arguments...); err != nil {
		return err
	}
	if message.Raw == "" {
		return errors.New("bitwarden: bw returned no session")
	}

	vault.state.Lock()
	defer vault.state.Unlock()
	if vault.settings.UnlocksWithApp != withApp {
		vault.settings.UnlocksWithApp = withApp
		// Only a convenience: failing to remember it must not stop a request.
		_ = writeSettings(vault.settingsPath, vault.settings)
	}
	return vault.hold(message.Raw)
}

// hold keeps a session for the duration chosen. The state must be locked.
func (vault *Vault) hold(session string) error {
	vault.session = session
	if vault.idle != nil {
		vault.idle.Stop()
		vault.idle = nil
	}
	if timeout := vault.settings.KeepUnlocked.idleTimeout(); timeout > 0 {
		vault.idle = time.AfterFunc(timeout, func() { _ = vault.Lock() })
	}
	if vault.settings.KeepUnlocked == KeepAfterRestart {
		if err := vault.keychain.Set(keychainService, keychainAccount, session); err != nil {
			return fmt.Errorf("bitwarden: store the session in the keychain: %w", err)
		}
	}
	return nil
}

// Lock forgets the session and the items read.
func (vault *Vault) Lock() error {
	vault.state.Lock()
	defer vault.state.Unlock()
	return vault.forget(vault.settings.KeepUnlocked)
}

// EndUse tells that the operation the vault was unlocked for is over.
func (vault *Vault) EndUse() error {
	vault.state.Lock()
	defer vault.state.Unlock()
	if vault.settings.KeepUnlocked != KeepForOneUse {
		return nil
	}
	return vault.forget(KeepForOneUse)
}

// forget locks the vault, held until now as keep. The state must be locked.
func (vault *Vault) forget(keep KeepUnlocked) error {
	vault.session = ""
	vault.items = map[string]item{}
	if vault.idle != nil {
		vault.idle.Stop()
		vault.idle = nil
	}
	if keep == KeepAfterRestart {
		if err := vault.keychain.Delete(keychainService, keychainAccount); err != nil {
			return fmt.Errorf("bitwarden: remove the session from the keychain: %w", err)
		}
	}
	return nil
}

// Synchronize downloads the vault, for items changed on another device.
func (vault *Vault) Synchronize() error {
	vault.commands.Lock()
	defer vault.commands.Unlock()

	session, err := vault.requireSession()
	if err != nil {
		return err
	}
	if err := vault.execute(context.Background(), commandTimeout, sessionEnvironment(session), nil, "sync"); err != nil {
		return err
	}
	vault.state.Lock()
	defer vault.state.Unlock()
	vault.items = map[string]item{}
	return nil
}

// Items lists the items a reference can point to, sorted by name, without
// their secrets. They are not kept: the list holds the whole vault.
func (vault *Vault) Items() ([]ItemSummary, error) {
	vault.commands.Lock()
	defer vault.commands.Unlock()

	session, err := vault.requireSession()
	if err != nil {
		return nil, err
	}
	vault.useItem("")
	var contents []item
	if err := vault.execute(context.Background(), commandTimeout, sessionEnvironment(session), &contents, "list", "items"); err != nil {
		return nil, err
	}
	summaries := make([]ItemSummary, 0, len(contents))
	for _, content := range contents {
		if summary := content.summary(); len(summary.Values) > 0 {
			summaries = append(summaries, summary)
		}
	}
	slices.SortStableFunc(summaries, func(first ItemSummary, second ItemSummary) int {
		return cmp.Compare(strings.ToLower(first.Name), strings.ToLower(second.Name))
	})
	return summaries, nil
}

// ReadReference returns the value a bitwarden:// reference points to.
func (vault *Vault) ReadReference(text string) (string, error) {
	parsed, err := parseReference(text)
	if err != nil {
		return "", err
	}

	vault.commands.Lock()
	defer vault.commands.Unlock()

	session, err := vault.requireSession()
	if err != nil {
		return "", err
	}
	content, found := vault.useItem(parsed.itemID)
	if !found {
		if err := vault.execute(context.Background(), commandTimeout, sessionEnvironment(session), &content, "get", "item", parsed.itemID); err != nil {
			return "", err
		}
		vault.keepItem(session, parsed.itemID, content)
	}
	return parsed.valueOf(content)
}

func (vault *Vault) requireSession() (string, error) {
	if session := vault.currentSession(); session != "" {
		return session, nil
	}
	if !vault.runner.isInstalled() {
		return "", ErrNotInstalled
	}
	return "", ErrLocked
}

// currentSession returns the session, read from the keychain after a restart.
func (vault *Vault) currentSession() string {
	vault.state.Lock()
	defer vault.state.Unlock()
	if vault.session == "" && vault.settings.KeepUnlocked == KeepAfterRestart {
		// Without the keychain, the user is asked to unlock again.
		vault.session, _, _ = vault.keychain.Get(keychainService, keychainAccount)
	}
	return vault.session
}

// useItem returns an item read before and postpones the idle lock.
func (vault *Vault) useItem(itemID string) (item, bool) {
	vault.state.Lock()
	defer vault.state.Unlock()
	if vault.idle != nil {
		vault.idle.Reset(vault.settings.KeepUnlocked.idleTimeout())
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
func (vault *Vault) execute(operationContext context.Context, timeout time.Duration, environment map[string]string, target any, arguments ...string) error {
	commandContext, cancel := context.WithTimeout(operationContext, timeout)
	defer cancel()

	output, err := vault.runner.run(commandContext, environment, append(arguments, "--response")...)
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
	if arguments[0] == "list" {
		// Lists are wrapped: {"object": "list", "data": [...]}.
		var list struct {
			Data json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(response.Data, &list); err != nil {
			return fmt.Errorf("bitwarden: bw %s returned unexpected data", arguments[0])
		}
		response.Data = list.Data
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
		_ = vault.Lock()
		return ErrLocked
	case strings.Contains(message, "not logged in"), strings.Contains(message, "No active account"):
		_ = vault.Lock()
		return ErrNotLoggedIn
	case strings.HasPrefix(message, "Not found"):
		return ErrItemNotFound
	default:
		return fmt.Errorf("bitwarden: %s", strings.TrimSpace(message))
	}
}
