package bitwarden

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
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
	failure     error
}

// fakeKeychain keeps the session in a map.
type fakeKeychain map[string]string

func (keychain fakeKeychain) Get(service string, account string) (string, bool, error) {
	value, found := keychain[service+"/"+account]
	return value, found, nil
}

func (keychain fakeKeychain) Set(service string, account string, value string) error {
	keychain[service+"/"+account] = value
	return nil
}

func (keychain fakeKeychain) Delete(service string, account string) error {
	delete(keychain, service+"/"+account)
	return nil
}

func (runner *fakeRunner) isInstalled() bool { return !runner.missing }

func (runner *fakeRunner) run(_ context.Context, environment map[string]string, arguments ...string) (string, error) {
	if runner.missing {
		return "", ErrNotInstalled
	}
	runner.calls = append(runner.calls, strings.Join(arguments, " "))
	runner.environment = environment
	if runner.failure != nil {
		return "", runner.failure
	}
	return runner.responses[arguments[0]], nil
}

func newFakeVault() (*Vault, *fakeRunner) {
	runner := &fakeRunner{responses: map[string]string{
		"unlock": `{"success":true,"data":{"object":"message","raw":"session-key"}}`,
		"get":    itemResponse,
		"sync":   `{"success":true,"data":{"object":"message"}}`,
	}}
	return newVault(runner, "", fakeKeychain{}), runner
}

func unlockedVault(t *testing.T) (*Vault, *fakeRunner) {
	t.Helper()
	vault, runner := newFakeVault()
	if err := vault.Unlock(context.Background(), "master"); err != nil {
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

	if err := vault.Unlock(context.Background(), "master"); err != nil {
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
	if err := vault.Unlock(context.Background(), "wrong"); err == nil || !strings.Contains(err.Error(), "Invalid master password") {
		t.Errorf("unexpected error %v", err)
	}
	if err := vault.UnlockWithApp(context.Background()); !errors.Is(err, ErrAppUnavailable) {
		t.Errorf("expected ErrAppUnavailable, got %v", err)
	}
	// Whatever bw prints may hold a secret.
	runner.responses["unlock"] = "session-key"
	if err := vault.Unlock(context.Background(), "master"); err == nil || strings.Contains(err.Error(), "session-key") {
		t.Errorf("the output of bw must stay out of errors, got %v", err)
	}
}

func TestVaultLocksWhenIdle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		vault, _ := unlockedVault(t)
		if err := vault.SetKeepUnlocked(KeepFifteenMinutes); err != nil {
			t.Fatal(err)
		}
		// Choosing another duration than one use keeps the session.
		reference := "bitwarden://" + itemID + "/password"

		for range 3 {
			time.Sleep(14 * time.Minute)
			if _, err := vault.ReadReference(reference); err != nil {
				t.Fatalf("expected each use to postpone the lock, got %v", err)
			}
		}
		time.Sleep(15 * time.Minute)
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

	if err := vault.Lock(); err != nil {
		t.Fatal(err)
	}
	if err := vault.Synchronize(); !errors.Is(err, ErrLocked) {
		t.Errorf("expected ErrLocked, got %v", err)
	}
}

func TestVaultIsUnlockedForOneUseByDefault(t *testing.T) {
	vault, _ := unlockedVault(t)
	if _, err := vault.ReadReference("bitwarden://" + itemID + "/password"); err != nil {
		t.Fatal(err)
	}
	if err := vault.EndUse(); err != nil {
		t.Fatal(err)
	}
	if vault.Status().Unlocked || len(vault.items) != 0 {
		t.Error("expected the vault to lock after one use")
	}

	if err := vault.SetKeepUnlocked(KeepUntilQuit); err != nil {
		t.Fatal(err)
	}
	if err := vault.Unlock(context.Background(), "master"); err != nil {
		t.Fatal(err)
	}
	if err := vault.EndUse(); err != nil || !vault.Status().Unlocked {
		t.Errorf("expected the vault to stay unlocked, got %v", err)
	}
	if err := vault.SetKeepUnlocked("forever"); !errors.Is(err, ErrInvalidKeepUnlocked) {
		t.Errorf("expected ErrInvalidKeepUnlocked, got %v", err)
	}
}

func TestSessionSurvivesARestartOnlyWhenChosen(t *testing.T) {
	_, runner := newFakeVault()
	settingsPath := filepath.Join(t.TempDir(), "awake", settingsFileName)
	keychain := fakeKeychain{}
	restart := func() *Vault { return newVault(runner, settingsPath, keychain) }

	vault := restart()
	if vault.Status().KeepUnlocked != KeepForOneUse {
		t.Fatalf("unexpected default %q", vault.Status().KeepUnlocked)
	}
	if err := vault.SetKeepUnlocked(KeepUntilQuit); err != nil {
		t.Fatal(err)
	}
	if err := vault.UnlockWithApp(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(keychain) != 0 || restart().Status().Unlocked || !restart().Status().UnlocksWithApp {
		t.Error("expected only the choices to be stored")
	}

	if err := vault.SetKeepUnlocked(KeepAfterRestart); err != nil {
		t.Fatal(err)
	}
	if !restart().Status().Unlocked {
		t.Error("expected the session to survive")
	}
	if err := restart().Lock(); err != nil || len(keychain) != 0 {
		t.Errorf("expected locking to remove the session, got %v", err)
	}

	if err := vault.Unlock(context.Background(), "master"); err != nil || len(keychain) != 1 {
		t.Fatalf("expected the session to be stored, got %v", err)
	}
	if err := restart().SetKeepUnlocked(KeepForOneUse); err != nil || len(keychain) != 0 {
		t.Errorf("expected a stricter choice to remove the session, got %v", err)
	}
}

func TestUnlockWithAppExplainsWhyItFailed(t *testing.T) {
	vault, runner := newFakeVault()
	runner.failure = appUnreachableError{minimumVersion: "2026.9.0"}
	if err := vault.UnlockWithApp(context.Background()); err == nil || !strings.Contains(err.Error(), "2026.9.0 or newer") {
		t.Errorf("expected the version the app needs, got %v", err)
	}
	runner.failure = context.Canceled
	if err := vault.UnlockWithApp(context.Background()); !errors.Is(err, context.Canceled) {
		t.Errorf("expected the cancellation, got %v", err)
	}
}

func TestItemsOffersReferencesWithoutSecrets(t *testing.T) {
	vault, runner := unlockedVault(t)
	const first, second = "3f1b2c4d-0000-4000-8000-000000000001", "3f1b2c4d-0000-4000-8000-000000000002"
	runner.responses["list"] = `{"success":true,"data":{"object":"list","data":[
		{"id":"` + first + `","name":"webhook","login":{"username":"ada","password":"hunter2"},"notes":null,
		 "fields":[{"name":"API key, test","value":"k-1"},{"name":"API key, test","value":"k-2"},{"name":"empty","value":null}]},
		{"id":"` + second + `","name":"Account","login":null,"notes":"n-1","fields":null},
		{"id":"x","name":"card","login":null,"notes":null}]}}`

	items, err := vault.Items()
	if err != nil {
		t.Fatal(err)
	}
	expected := []ItemSummary{
		{ID: second, Name: "Account", Values: []ItemValue{{Label: "Notes", Reference: "bitwarden://" + second + "/notes"}}},
		{ID: first, Name: "webhook", Username: "ada", Values: []ItemValue{
			{Label: "Password", Reference: "bitwarden://" + first + "/password"},
			{Label: "Username", Reference: "bitwarden://" + first + "/username"},
			{Label: "API key, test", Reference: "bitwarden://" + first + "/field/API%20key%2C%20test"},
		}},
	}
	if !reflect.DeepEqual(items, expected) {
		t.Errorf("unexpected items %+v", items)
	}
	for _, offered := range items {
		for _, value := range offered.Values {
			if _, err := parseReference(value.Reference); err != nil || strings.ContainsAny(value.Reference, " ,") {
				t.Errorf("unreadable reference %q: %v", value.Reference, err)
			}
		}
	}
}
