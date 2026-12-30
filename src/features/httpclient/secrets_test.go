package httpclient

import (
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
	return variables.SecretLayer("secret", []string{"token", "password", "added"}, func(names []string) (map[string]string, error) {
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

	if _, err := service.CopyAsCurl(t.TempDir(), "collections/secrets.yaml", ""); err != nil {
		t.Fatalf("copy as curl: %v", err)
	}
	if !slices.Equal(read, []string{"token"}) {
		t.Errorf("expected only the token to be read, got %v", read)
	}
}
