package httpclient

import (
	"strings"
	"testing"

	"github.com/awake-client/awake/src/domain"
	"github.com/awake-client/awake/src/shared/variables"
)

func TestCopyWithoutCredentials(t *testing.T) {
	bearer := func(value string) *domain.Authentication {
		return &domain.Authentication{Type: domain.AuthenticationBearer, Token: value}
	}
	tests := []struct {
		name     string
		request  domain.Request
		expected []string
	}{
		{"bearer", domain.Request{URL: "https://example.com", Authentication: bearer("hunter2")}, []string{"'Authorization: Bearer YOUR_TOKEN'"}},
		{"basic", domain.Request{
			URL:            "https://example.com",
			Authentication: &domain.Authentication{Type: domain.AuthenticationBasic, Username: "hunter2", Password: "hunter2"},
		}, []string{"'Authorization: Basic YOUR_CREDENTIALS'"}},
		{"oauth2 asks for no token", domain.Request{
			URL:            "https://example.com",
			Authentication: &domain.Authentication{Type: domain.AuthenticationOAuth2, GrantType: domain.OAuth2GrantType("client-credentials"), ClientSecret: "hunter2"},
		}, []string{"'Authorization: Bearer YOUR_TOKEN'"}},
		{"api key in the query", domain.Request{
			URL:            "https://example.com",
			Authentication: &domain.Authentication{Type: domain.AuthenticationAPIKey, Key: "appid", Value: "hunter2", Location: "query"},
		}, []string{"?appid=YOUR_API_KEY'"}},
		{"secret variables", domain.Request{
			URL:     "https://example.com/{{password}}",
			Headers: []domain.Header{{Name: "X-Trace", Value: "{{password}}-{{region}}", Enabled: true}},
			Body:    &domain.Body{Type: domain.BodyJSON, Content: `{"a":"{{password}}"}`},
		}, []string{"example.com/YOUR_PASSWORD'", "'X-Trace: YOUR_PASSWORD-eu'", `{"a":"YOUR_PASSWORD"}`}},
		{"names of credentials", domain.Request{
			Method: "POST",
			URL:    "https://hunter2@example.com/?api_key=hunter2&page=2",
			Headers: []domain.Header{
				{Name: "Authorization", Value: "Bearer hunter2", Enabled: true},
				{Name: "X-Auth-Token", Value: "hunter2", Enabled: true},
				{Name: "Cookie", Value: "session=hunter2", Enabled: true},
			},
			Body: &domain.Body{Type: domain.BodyFormURLEncoded, Fields: []domain.Parameter{
				{Name: "clientSecret", Value: "hunter2", Enabled: true}, {Name: "user", Value: "ada", Enabled: true},
			}},
		}, []string{
			"YOUR_CREDENTIALS@example.com/?api_key=YOUR_API_KEY&page=2'", "'Authorization: Bearer YOUR_TOKEN'",
			"'X-Auth-Token: YOUR_X_AUTH_TOKEN'", "'Cookie: YOUR_COOKIE'", "clientSecret=YOUR_CLIENT_SECRET&user=ada",
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.request.Method == "" {
				test.request.Method = "GET"
			}
			read := []string{}
			service := newTestService(t, labeledSource{
				request: test.request,
				layers:  []variables.Layer{secretLayer(&read), {Values: map[string]string{"region": "eu"}}},
			})
			command, err := service.CopyAs(t.TempDir(), "users.yaml", "", CopyFormatCurl, false)
			if err != nil {
				t.Fatalf("copy: %v", err)
			}
			for _, expected := range test.expected {
				if !strings.Contains(command, expected) {
					t.Errorf("expected %q in:\n%s", expected, command)
				}
			}
			if strings.Contains(command, "hunter2") {
				t.Errorf("a credential is left in:\n%s", command)
			}
			if len(read) != 0 {
				t.Errorf("expected no secret to be read, got %v", read)
			}
		})
	}
}

func TestPlaceholderFor(t *testing.T) {
	for name, expected := range map[string]string{
		"apiToken":   "YOUR_API_TOKEN",
		"X-Api-Key":  "YOUR_X_API_KEY",
		"$signature": "YOUR_SIGNATURE",
	} {
		if placeholder := placeholderFor(name); placeholder != expected {
			t.Errorf("expected %s for %s, got %s", expected, name, placeholder)
		}
	}
}
