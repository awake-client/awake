package bitwarden

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

const (
	itemID       = "3f1b2c4d-0000-4000-8000-00000000abcd"
	itemResponse = `{"success":true,"data":{"object":"item","login":{"username":"ada","password":"hunter2"},"notes":null,"fields":[{"name":"API key","value":"k-1","type":1},{"name":"empty","value":null,"type":0}]}}`
)

// fakeRunner answers by command name and records the calls.
type fakeRunner struct {
	missing     bool
	responses   map[string]string
	calls       []string
	environment map[string]string
}

func (runner *fakeRunner) isInstalled() bool { return !runner.missing }

func (runner *fakeRunner) run(_ context.Context, environment map[string]string, arguments ...string) (string, error) {
	if runner.missing {
		return "", ErrNotInstalled
	}
	runner.calls = append(runner.calls, strings.Join(arguments, " "))
	runner.environment = environment
	return runner.responses[arguments[0]], nil
}

func newFakeVault() (*Vault, *fakeRunner) {
	runner := &fakeRunner{responses: map[string]string{
		"unlock": `{"success":true,"data":{"object":"message","raw":"session-key"}}`,
		"get":    itemResponse,
		"sync":   `{"success":true,"data":{"object":"message"}}`,
	}}
	return &Vault{runner: runner, items: map[string]item{}}, runner
}

func unlockedVault(t *testing.T) (*Vault, *fakeRunner) {
	t.Helper()
	vault, runner := newFakeVault()
	if err := vault.Unlock("master"); err != nil {
		t.Fatalf("unlock: %v", err)
	}
	return vault, runner
}

func TestUnlockKeepsThePasswordOutOfTheArguments(t *testing.T) {
	vault, runner := unlockedVault(t)

	if !slices.Equal(runner.calls, []string{"unlock --passwordenv AWAKE_BW_PASSWORD --response"}) {
		t.Errorf("unexpected commands %v", runner.calls)
	}
	if runner.environment[passwordVariable] != "master" {
		t.Error("expected the password in the environment of bw")
	}
	if !vault.Status().Unlocked {
		t.Error("expected the vault to be unlocked")
	}
}

func TestReadReferenceReturnsEachKindOfValue(t *testing.T) {
	vault, runner := unlockedVault(t)
	prefix := "bitwarden://" + itemID + "/"

	for path, expected := range map[string]string{"password": "hunter2", "username": "ada", "field/API%20key": "k-1"} {
		if value, err := vault.ReadReference(prefix + path); err != nil || value != expected {
			t.Errorf("%s: expected %q, got %q, %v", path, expected, value, err)
		}
	}
	for _, path := range []string{"notes", "field/empty", "field/other"} {
		if _, err := vault.ReadReference(prefix + path); !errors.Is(err, ErrFieldNotFound) {
			t.Errorf("%s: expected ErrFieldNotFound, got %v", path, err)
		}
	}
	if len(runner.calls) != 2 || runner.calls[1] != "get item "+itemID+" --response" {
		t.Errorf("expected the item to be read once, got %v", runner.calls)
	}
	if runner.environment[sessionVariable] != "session-key" {
		t.Error("expected the session in the environment of bw")
	}
}

func TestReadReferenceRefusesOtherForms(t *testing.T) {
	vault, runner := unlockedVault(t)
	runner.calls = nil

	for _, text := range []string{
		"bitwarden://" + itemID, "bitwarden://" + itemID + "/", "bitwarden://" + itemID + "/totp", "bitwarden://" + itemID + "/field/",
		"bitwarden://my-item/password", "bitwarden://--session/password", "other://" + itemID + "/password",
	} {
		if _, err := vault.ReadReference(text); !errors.Is(err, ErrInvalidReference) {
			t.Errorf("%s: expected ErrInvalidReference, got %v", text, err)
		}
	}
	if len(runner.calls) != 0 {
		t.Errorf("expected bw not to run, got %v", runner.calls)
	}
}

func TestReadReferenceNeedsAnUnlockedVault(t *testing.T) {
	vault, runner := newFakeVault()
	reference := "bitwarden://" + itemID + "/password"

	if _, err := vault.ReadReference(reference); !errors.Is(err, ErrLocked) || len(runner.calls) != 0 {
		t.Errorf("expected ErrLocked without running bw, got %v, %v", err, runner.calls)
	}

	if err := vault.Unlock("master"); err != nil {
		t.Fatal(err)
	}
	runner.responses["get"] = `{"success":false,"message":"Vault is locked."}`
	if _, err := vault.ReadReference(reference); !errors.Is(err, ErrLocked) || vault.Status().Unlocked {
		t.Errorf("expected a session ended elsewhere to lock the vault, got %v", err)
	}

	runner.missing = true
	if _, err := vault.ReadReference(reference); !errors.Is(err, ErrNotInstalled) {
		t.Errorf("expected ErrNotInstalled, got %v", err)
	}
}

func TestFailuresAreExplained(t *testing.T) {
	cases := []struct {
		message  string
		expected error
	}{
		{"You are not logged in.", ErrNotLoggedIn},
		{"Not found.", ErrItemNotFound},
	}
	for _, test := range cases {
		vault, runner := unlockedVault(t)
		runner.responses["get"] = `{"success":false,"message":"` + test.message + `"}`
		if _, err := vault.ReadReference("bitwarden://" + itemID + "/password"); !errors.Is(err, test.expected) {
			t.Errorf("%s: expected %v, got %v", test.message, test.expected, err)
		}
	}

	vault, runner := newFakeVault()
	runner.responses["unlock"] = `{"success":false,"message":"Invalid master password."}`
	if err := vault.Unlock("wrong"); err == nil || !strings.Contains(err.Error(), "Invalid master password") {
		t.Errorf("unexpected error %v", err)
	}
	if err := vault.UnlockWithApp(); !errors.Is(err, ErrAppUnavailable) {
		t.Errorf("expected ErrAppUnavailable, got %v", err)
	}
	// Whatever bw prints may hold a secret.
	runner.responses["unlock"] = "session-key"
	if err := vault.Unlock("master"); err == nil || strings.Contains(err.Error(), "session-key") {
		t.Errorf("the output of bw must stay out of errors, got %v", err)
	}
}

func TestVaultLocksWhenIdle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		vault, _ := unlockedVault(t)
		reference := "bitwarden://" + itemID + "/password"

		for range 3 {
			time.Sleep(IdleTimeout - time.Minute)
			if _, err := vault.ReadReference(reference); err != nil {
				t.Fatalf("expected each use to postpone the lock, got %v", err)
			}
		}
		time.Sleep(IdleTimeout)
		synctest.Wait()
		if vault.Status().Unlocked || len(vault.items) != 0 {
			t.Error("expected the session and the items to be forgotten")
		}
	})
}

func TestSynchronizeReadsItemsAgain(t *testing.T) {
	vault, runner := unlockedVault(t)
	reference := "bitwarden://" + itemID + "/password"
	_, _ = vault.ReadReference(reference)
	if err := vault.Synchronize(); err != nil {
		t.Fatalf("synchronize: %v", err)
	}
	runner.responses["get"] = strings.Replace(itemResponse, "hunter2", "changed", 1)
	if value, err := vault.ReadReference(reference); err != nil || value != "changed" {
		t.Errorf("expected the new value, got %q, %v", value, err)
	}

	vault.Lock()
	if err := vault.Synchronize(); !errors.Is(err, ErrLocked) {
		t.Errorf("expected ErrLocked, got %v", err)
	}
}
