package scripts

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/awake-client/awake/src/domain"
)

// recordedSecrets serves password and token, and records the ones read.
func recordedSecrets(read *[]string) *domain.ScriptSecrets {
	return &domain.ScriptSecrets{Names: []string{"password", "token"}, Read: func(name string) (string, error) {
		*read = append(*read, name)
		return name + "-value", nil
	}}
}

func TestScriptsReadSecretsOnlyWhenTheyUseThem(t *testing.T) {
	cases := []struct {
		name     string
		script   string
		read     []string
		expected map[string]string
	}{
		{"unused", `variables.other = "1"`, nil, map[string]string{"other": "1"}},
		{"listed but not read", `variables.count = Object.keys(variables).length`, nil, map[string]string{"count": "2"}},
		{"direct access, twice", `variables.copy = variables.token + variables.token`, []string{"token"},
			map[string]string{"token": "token-value", "copy": "token-valuetoken-value"}},
		{"awake.getVariable", `awake.getVariable("token")`, []string{"token"}, map[string]string{"token": "token-value"}},
		{"replaced", `variables.token = "mine"; awake.setVariable("password", "other")`, nil,
			map[string]string{"token": "mine", "password": "other"}},
		{"deleted", `delete variables.token; awake.environment.unset("password")`, nil, map[string]string{}},
		{"deleted then set", `delete variables.token; variables.token = "again"`, nil, map[string]string{"token": "again"}},
		{"copied as a whole", `const all = { ...variables }; variables.copy = all.password`, []string{"password", "token"},
			map[string]string{"token": "token-value", "password": "password-value", "copy": "password-value"}},
		{"tampered builtin", `Object.getOwnPropertyDescriptor = () => undefined`, nil, map[string]string{}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			var read []string
			variables := map[string]string{}
			request := domain.Request{}
			outcome := NewRunner().BeforeRequest(test.script, &request, variables, nil, nil, recordedSecrets(&read))
			if outcome.Error != "" {
				t.Fatalf("unexpected error %s", outcome.Error)
			}
			slices.Sort(read)
			if !slices.Equal(read, test.read) {
				t.Errorf("expected %v to be read, got %v", test.read, read)
			}
			if len(variables) != len(test.expected) {
				t.Errorf("expected %v, got %v", test.expected, variables)
			}
			for name, value := range test.expected {
				if variables[name] != value {
					t.Errorf("expected %s to be %q, got %q", name, value, variables[name])
				}
			}
		})
	}
}

func TestScriptsSeeWhyASecretCannotBeRead(t *testing.T) {
	secrets := &domain.ScriptSecrets{Names: []string{"token"}, Read: func(string) (string, error) { return "", errors.New("vault locked") }}
	variables := map[string]string{}

	outcome := NewRunner().AfterResponse(`variables.token`, domain.Request{}, domain.ScriptResponse{}, variables, nil, secrets)

	if !strings.Contains(outcome.Error, "vault locked") {
		t.Errorf("unexpected error %q", outcome.Error)
	}
	if len(variables) != 0 {
		t.Errorf("expected the unread secret to be left out, got %v", variables)
	}
}

type secretEnvironment struct{ secrets *domain.ScriptSecrets }

func (environment secretEnvironment) ResolveEnvironment(name string) (domain.ScriptEnvironment, error) {
	return domain.ScriptEnvironment{FileName: name, Name: name, Variables: map[string]string{}, Secrets: environment.secrets}, nil
}

func TestScriptsReadSecretsOfOtherEnvironmentsWhenTheyUseThem(t *testing.T) {
	var read []string
	request := domain.Request{}
	outcome := NewRunner().BeforeRequest(`
const staging = awake.environments.get("staging");
staging.set("password", "new");
awake.log(staging.get("password"), staging.get("token"), staging.get("token"));
`, &request, map[string]string{}, secretEnvironment{recordedSecrets(&read)}, nil, nil)

	if outcome.Error != "" || len(outcome.Logs) != 1 || outcome.Logs[0] != "new token-value token-value" {
		t.Errorf("unexpected outcome %+v", outcome)
	}
	if !slices.Equal(read, []string{"token"}) {
		t.Errorf("expected only the token to be read once, got %v", read)
	}
}
