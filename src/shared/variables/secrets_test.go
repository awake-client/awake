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

func only(names ...string) func(string) bool {
	return func(name string) bool { return slices.Contains(names, name) }
}

func TestLoadSecretsReadsOnlyWhatIsNeeded(t *testing.T) {
	var asked []string
	layers := []Layer{
		{Values: map[string]string{"baseUrl": "https://example.com"}},
		SecretLayer("secret", []string{"token", "password"}, recordingLoader(map[string]string{"token": "abc", "password": "hunter2"}, &asked)),
	}
	values := Maps(layers)

	if err := LoadSecrets(layers, only("token")); err != nil {
		t.Fatalf("load secrets: %v", err)
	}
	result, err := Interpolate("{{baseUrl}}/{{token}}", values...)
	if err != nil || result != "https://example.com/abc" {
		t.Fatalf("expected the maps taken earlier to see the secret, got %q, %v", result, err)
	}

	if err := LoadSecrets(layers, AllSecrets); err != nil {
		t.Fatalf("load every secret: %v", err)
	}
	if !reflect.DeepEqual(asked, []string{"token", "password"}) {
		t.Errorf("expected each secret to be read once, got %v", asked)
	}
}

func TestLoadSecretsSkipsOverriddenSecrets(t *testing.T) {
	var global, collection []string
	layers := []Layer{
		SecretLayer("secret", []string{"token", "password", "region"}, recordingLoader(map[string]string{"token": "global", "password": "global"}, &global)),
		{Values: map[string]string{"region": "eu"}},
		SecretLayer("secret", []string{"token", "password"}, recordingLoader(map[string]string{"token": "collection"}, &collection)),
	}

	if err := LoadSecrets(layers, AllSecrets); err != nil {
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
	layers := []Layer{SecretLayer("secret", []string{"token"}, func([]string) (map[string]string, error) { return nil, failure })}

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
		SecretLayer("secret", []string{"token", "password"}, nil),
	}

	if names := SecretNames(layers); !reflect.DeepEqual(names, []string{"password", "token"}) {
		t.Errorf("unexpected names %v", names)
	}
}
