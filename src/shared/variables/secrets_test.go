package variables

import (
	"errors"
	"reflect"
	"slices"
	"testing"
)

// recordingLoader serves values and records the names it is asked for.
func recordingLoader(values map[string]string, asked *[]string) SecretLoader {
	return func(names []string) (map[string]string, error) {
		*asked = append(*asked, names...)
		found := map[string]string{}
		for _, name := range names {
			if value, exists := values[name]; exists {
				found[name] = value
			}
		}
		return found, nil
	}
}

func only(names ...string) func(Secret) bool {
	return func(secret Secret) bool { return slices.Contains(names, secret.Name) }
}

func keychain(names ...string) []Secret {
	secrets := []Secret{}
	for _, name := range names {
		secrets = append(secrets, Secret{Name: name})
	}
	return secrets
}

func TestLoadSecretsReadsOnlyWhatIsNeeded(t *testing.T) {
	var asked []string
	layers := []Layer{
		{Values: map[string]string{"baseUrl": "https://example.com"}},
		SecretLayer("secret", keychain("token", "password"), recordingLoader(map[string]string{"token": "abc", "password": "hunter2"}, &asked)),
	}
	values := Maps(layers)

	if err := LoadSecrets(layers, only("token")); err != nil {
		t.Fatalf("load secrets: %v", err)
	}
	result, err := Interpolate("{{baseUrl}}/{{token}}", values...)
	if err != nil || result != "https://example.com/abc" {
		t.Fatalf("expected the maps taken earlier to see the secret, got %q, %v", result, err)
	}

	if err := LoadSecrets(layers, KeychainSecrets); err != nil {
		t.Fatalf("load every secret: %v", err)
	}
	if !reflect.DeepEqual(asked, []string{"token", "password"}) {
		t.Errorf("expected each secret to be read once, got %v", asked)
	}
}

func TestLoadSecretsSkipsOverriddenSecrets(t *testing.T) {
	var global, collection []string
	layers := []Layer{
		SecretLayer("secret", keychain("token", "password", "region"), recordingLoader(map[string]string{"token": "global", "password": "global"}, &global)),
		{Values: map[string]string{"region": "eu"}},
		SecretLayer("secret", keychain("token", "password"), recordingLoader(map[string]string{"token": "collection"}, &collection)),
	}

	if err := LoadSecrets(layers, KeychainSecrets); err != nil {
		t.Fatalf("load secrets: %v", err)
	}
	if !reflect.DeepEqual(global, []string{"password"}) {
		t.Errorf("expected only the secret without a stronger value, got %v", global)
	}
	result, err := Interpolate("{{token}} {{password}} {{region}}", Maps(layers)...)
	if err != nil || result != "collection global eu" {
		t.Errorf("unexpected result %q, %v", result, err)
	}
}

func TestLoadSecretsReportsAFailure(t *testing.T) {
	failure := errors.New("locked")
	layers := []Layer{SecretLayer("secret", keychain("token"), func([]string) (map[string]string, error) { return nil, failure })}

	if err := LoadSecrets(layers, only("other")); err != nil {
		t.Errorf("a secret that is not needed must not be read: %v", err)
	}
	if err := LoadSecrets(layers, only("token")); !errors.Is(err, failure) {
		t.Errorf("expected the failure, got %v", err)
	}
}

func TestSecretNamesIncludesUnloadedSecrets(t *testing.T) {
	layers := []Layer{
		{Values: map[string]string{"baseUrl": "https://example.com"}},
		{Values: map[string]string{"token": "abc"}, Secret: true},
		SecretLayer("secret", keychain("token", "password"), nil),
	}

	if names := SecretNames(layers); !reflect.DeepEqual(names, []string{"password", "token"}) {
		t.Errorf("unexpected names %v", names)
	}
}

func TestUnreadSecretsHideTheValuesTheyOverride(t *testing.T) {
	var keychainReads, vaultReads []string
	layers := []Layer{
		{Values: map[string]string{"token": "default", "region": "eu"}},
		SecretLayer("secret", keychain("token", "password"), recordingLoader(map[string]string{"token": "old", "password": "hunter2"}, &keychainReads)),
		SecretLayer("secret", []Secret{{Name: "token", External: true}, {Name: "region", External: true}}, recordingLoader(map[string]string{"token": "vault"}, &vaultReads)),
		{Values: map[string]string{"region": "us"}},
	}

	if err := LoadSecrets(layers, KeychainSecrets); err != nil {
		t.Fatalf("load keychain secrets: %v", err)
	}
	if !reflect.DeepEqual(keychainReads, []string{"password"}) || len(vaultReads) != 0 {
		t.Errorf("expected only the password to be read, got %v and %v", keychainReads, vaultReads)
	}
	if unread := UnreadSecrets(layers); !reflect.DeepEqual(unread, []string{"token"}) {
		t.Errorf("expected the token to be unread, got %v", unread)
	}

	if err := LoadSecrets(layers, only("token")); err != nil {
		t.Fatalf("load the token: %v", err)
	}
	if result, err := Interpolate("{{token}}", Maps(layers)...); err != nil || result != "vault" {
		t.Errorf("unexpected token %q, %v", result, err)
	}
	if unread := UnreadSecrets(layers); len(unread) != 0 {
		t.Errorf("expected no unread secret, got %v", unread)
	}
}

func TestEffectiveSecretNamesLeavesOutOverriddenSecrets(t *testing.T) {
	layers := []Layer{
		{Values: map[string]string{"token": "default"}},
		SecretLayer("secret", keychain("token", "region"), nil),
		{Values: map[string]string{"region": "eu"}},
		{Values: map[string]string{"password": "hunter2"}, Secret: true},
	}
	if names := EffectiveSecretNames(layers); !reflect.DeepEqual(names, []string{"password", "token"}) {
		t.Errorf("unexpected names %v", names)
	}
}
