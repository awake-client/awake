package httpclient

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/awake-client/awake/src/domain"
	"github.com/awake-client/awake/src/features/scripts"
	"github.com/awake-client/awake/src/shared/variables"
)

// secretLayer declares three secrets and records the ones that are read.
func secretLayer(read *[]string) variables.Layer {
	stored := map[string]string{"token": "abc", "password": "hunter2", "added": "late"}
	return variables.SecretLayer("secret", []variables.Secret{{Name: "token"}, {Name: "password"}, {Name: "added"}}, func(names []string) (map[string]string, error) {
		*read = append(*read, names...)
		values := map[string]string{}
		for _, name := range names {
			values[name] = stored[name]
		}
		return values, nil
	})
}

func TestSendReadsOnlyTheSecretsItNeeds(t *testing.T) {
	var received http.Header
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		received = request.Header
		_, _ = writer.Write([]byte(`ok`))
	}))
	defer server.Close()

	every := []string{"added", "password", "token"}
	cases := []struct {
		name     string
		change   func(*domain.Request)
		host     *fakePluginHost
		expected []string
	}{
		{"placeholder", func(*domain.Request) {}, nil, []string{"token"}},
		{"pre-request script", func(request *domain.Request) {
			request.Scripts = &domain.Scripts{PreRequest: "variables.copy = variables.password"}
		}, nil, every},
		{"post-response script", func(request *domain.Request) {
			request.Scripts = &domain.Scripts{PostResponse: "variables.copy = variables.password"}
		}, nil, every},
		{"hook without the permission", func(*domain.Request) {}, &fakePluginHost{}, []string{"token"}},
		{"placeholder added by a hook", func(*domain.Request) {}, &fakePluginHost{addedHeader: "{{added}}"}, []string{"added", "token"}},
		{"hook with the permission", func(*domain.Request) {}, &fakePluginHost{hooksReadSecrets: true}, every},
		{"plugin authentication", func(request *domain.Request) {
			request.Authentication = &domain.Authentication{Type: domain.PluginAuthenticationType("signer", "hmac")}
		}, &fakePluginHost{}, every},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			read := []string{}
			request := domain.Request{
				Name:    "Secrets",
				Method:  domain.MethodGet,
				URL:     server.URL,
				Headers: []domain.Header{{Name: "X-Token", Value: "{{token}}", Enabled: true}},
			}
			test.change(&request)
			service := newTestService(t, labeledSource{request: request, layers: []variables.Layer{secretLayer(&read)}})
			SetScriptRunner(service, scripts.NewRunner())
			if test.host != nil {
				SetPluginHost(service, test.host)
			}

			response, err := service.Send(t.TempDir(), "collections/secrets.yaml", "")
			if err != nil {
				t.Fatalf("send: %v", err)
			}
			defer service.Close(response.ID)

			slices.Sort(read)
			if !slices.Equal(read, test.expected) {
				t.Errorf("expected %v to be read, got %v", test.expected, read)
			}
			if received.Get("X-Token") != "abc" {
				t.Errorf("unexpected token %q", received.Get("X-Token"))
			}
			if test.host != nil && test.host.addedHeader != "" && received.Get("X-Added") != "late" {
				t.Errorf("expected the secret of the added placeholder, got %q", received.Get("X-Added"))
			}
		})
	}
}

func TestCopyAsCurlIgnoresTheSecretsOfScripts(t *testing.T) {
	read := []string{}
	service := newTestService(t, labeledSource{
		request: domain.Request{
			Name:    "Secrets",
			Method:  domain.MethodGet,
			URL:     "https://example.com/{{token}}",
			Scripts: &domain.Scripts{PreRequest: "variables.copy = variables.password"},
		},
		layers: []variables.Layer{secretLayer(&read)},
	})

	if _, err := service.CopyAs(t.TempDir(), "collections/secrets.yaml", "", CopyFormatCurl, true); err != nil {
		t.Fatalf("copy as curl: %v", err)
	}
	if !slices.Equal(read, []string{"token"}) {
		t.Errorf("expected only the token to be read, got %v", read)
	}
}

// vaultLayer declares token and password in a password manager.
func vaultLayer(read *[]string, failure error) variables.Layer {
	return variables.SecretLayer("secret", []variables.Secret{{Name: "token", External: true}, {Name: "password", External: true}}, func(names []string) (map[string]string, error) {
		*read = append(*read, names...)
		if failure != nil {
			return nil, failure
		}
		values := map[string]string{}
		for _, name := range names {
			values[name] = "vault-" + name
		}
		return values, nil
	})
}

func TestSendReadsAPasswordManagerOnlyWhenUsed(t *testing.T) {
	var received string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		received = request.Header.Get("X-Token")
		_, _ = writer.Write([]byte(`ok`))
	}))
	defer server.Close()

	cases := []struct {
		name     string
		header   string
		script   string
		read     []string
		received string
	}{
		{"unused", "none", "variables.other = 1", nil, "none"},
		{"placeholder", "{{token}}", "", []string{"token"}, "vault-token"},
		{"script", "{{copy}}", "variables.copy = variables.password", []string{"password"}, "vault-password"},
		{"weaker value hidden from the script", "{{copy}}", "variables.copy = variables.token", []string{"token"}, "vault-token"},
		{"placeholder added by the script", "none", `request.headers["X-Token"] = "{{token}}"`, []string{"token"}, "vault-token"},
		{"replaced by the script", "none", `variables.token = "mine"; request.headers["X-Token"] = "{{token}}"`, nil, "mine"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			var read []string
			service := newTestService(t, labeledSource{
				request: domain.Request{
					Name:    "Vault",
					Method:  domain.MethodGet,
					URL:     server.URL,
					Headers: []domain.Header{{Name: "X-Token", Value: test.header, Enabled: true}},
					Scripts: &domain.Scripts{PreRequest: test.script},
				},
				layers: []variables.Layer{{Values: map[string]string{"token": "weaker"}}, vaultLayer(&read, nil)},
			})
			SetScriptRunner(service, scripts.NewRunner())
			SetPluginHost(service, &fakePluginHost{hooksReadSecrets: true})

			response, err := service.Send(t.TempDir(), "collections/vault.yaml", "")
			if err != nil {
				t.Fatalf("send: %v", err)
			}
			defer service.Close(response.ID)
			if response.PreRequestOutcome.Error != "" {
				t.Fatalf("script: %s", response.PreRequestOutcome.Error)
			}
			if !slices.Equal(read, test.read) {
				t.Errorf("expected %v to be read, got %v", test.read, read)
			}
			if received != test.received {
				t.Errorf("expected %q, got %q", test.received, received)
			}
		})
	}
}

func TestSendStopsWhenTheScriptCannotReadItsSecret(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	defer server.Close()

	var read []string
	failure := errors.New("vault locked")
	service := newTestService(t, labeledSource{
		request: domain.Request{
			Name: "Vault", Method: domain.MethodGet, URL: server.URL,
			Scripts: &domain.Scripts{PreRequest: "variables.copy = variables.token"},
		},
		layers: []variables.Layer{vaultLayer(&read, failure)},
	})
	SetScriptRunner(service, scripts.NewRunner())

	if _, err := service.Send(t.TempDir(), "collections/vault.yaml", ""); !errors.Is(err, failure) {
		t.Errorf("expected the failure of the vault, got %v", err)
	}
	if called {
		t.Error("the request must not be sent without its secret")
	}
}

func TestResolveVariablesNeverOpensAPasswordManager(t *testing.T) {
	var read []string
	service := newTestService(t, labeledSource{
		layers: []variables.Layer{{Source: "workspace", Values: map[string]string{"token": "weaker"}}, vaultLayer(&read, nil)},
	})

	resolved, err := service.ResolveVariables("/workspace", "collections/vault.yaml", "dev")
	if err != nil {
		t.Fatalf("resolve variables: %v", err)
	}
	expected := []ResolvedVariable{{Name: "password", Source: "secret", Secret: true}, {Name: "token", Source: "secret", Secret: true}}
	if !slices.Equal(resolved, expected) {
		t.Errorf("unexpected variables %+v", resolved)
	}
	if len(read) != 0 {
		t.Errorf("expected nothing to be read, got %v", read)
	}
}
