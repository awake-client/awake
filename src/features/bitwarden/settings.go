package bitwarden

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/awake-client/awake/src/shared/files"
)

const settingsFileName = "bitwarden.yaml"

// KeepUnlocked tells how long the vault stays unlocked.
type KeepUnlocked string

const (
	// KeepForOneUse locks the vault after the operation it was unlocked for.
	KeepForOneUse KeepUnlocked = "one-use"
	// KeepFifteenMinutes and KeepFourHours lock it when unused for that long.
	KeepFifteenMinutes KeepUnlocked = "15-minutes"
	KeepFourHours      KeepUnlocked = "4-hours"
	// KeepUntilQuit holds the session in memory while Awake runs.
	KeepUntilQuit KeepUnlocked = "until-quit"
	// KeepAfterRestart also stores the session in the system keychain.
	KeepAfterRestart KeepUnlocked = "after-restart"
)

// ErrInvalidKeepUnlocked is returned for an unknown duration.
var ErrInvalidKeepUnlocked = errors.New("bitwarden: unknown duration")

func (keep KeepUnlocked) isValid() bool {
	switch keep {
	case KeepForOneUse, KeepFifteenMinutes, KeepFourHours, KeepUntilQuit, KeepAfterRestart:
		return true
	default:
		return false
	}
}

// idleTimeout returns how long the vault may stay unused, 0 for no limit.
func (keep KeepUnlocked) idleTimeout() time.Duration {
	switch keep {
	case KeepUntilQuit, KeepAfterRestart:
		return 0
	case KeepFourHours:
		return 4 * time.Hour
	default:
		// For one use, this only matters if the end of it is never told.
		return 15 * time.Minute
	}
}

// settings are personal: they live in the user configuration directory.
type settings struct {
	KeepUnlocked KeepUnlocked `yaml:"keepUnlocked,omitempty"`
	// UnlocksWithApp remembers that the Bitwarden app unlocked the vault last.
	UnlocksWithApp bool `yaml:"unlocksWithApp,omitempty"`
}

// DefaultSettingsPath returns the settings file used outside tests.
func DefaultSettingsPath() (string, error) {
	configurationDirectory, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("bitwarden: locate the user configuration directory: %w", err)
	}
	return filepath.Join(configurationDirectory, "awake", settingsFileName), nil
}

// readSettings falls back to the strictest duration when the file is missing
// or cannot be used.
func readSettings(path string) settings {
	stored := settings{}
	if content, err := os.ReadFile(path); err == nil && yaml.Unmarshal(content, &stored) != nil {
		stored = settings{}
	}
	if !stored.KeepUnlocked.isValid() {
		stored.KeepUnlocked = KeepForOneUse
	}
	return stored
}

// writeSettings saves the settings; an empty path keeps them in memory only.
func writeSettings(path string, stored settings) error {
	if path == "" {
		return nil
	}
	content, err := yaml.Marshal(stored)
	if err != nil {
		return fmt.Errorf("bitwarden: write settings: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("bitwarden: write settings: %w", err)
	}
	if err := files.WriteAtomically(path, content); err != nil {
		return fmt.Errorf("bitwarden: write settings: %w", err)
	}
	return nil
}
