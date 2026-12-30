package httpclient

import (
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/awake-client/awake/src/domain"
	"github.com/awake-client/awake/src/features/scripts"
	"github.com/awake-client/awake/src/shared/variables"
)

type fakeSource struct {
	request domain.Request
	layers  []map[string]string
	err     error
}

func (source fakeSource) LoadRequest(_ string, _ string) (domain.Request, error) {
	return source.request, source.err
}

func (source fakeSource) LoadVariableLayers(_ string, _ string, _ string) ([]variables.Layer, error) {
	return variables.Unlabeled(source.layers...), nil
}

func TestSendInterpolatesRequestAndAuthentication(t *testing.T) {
	var received struct {
		method        string
		query         string
		authorization string
		customHeader  string
		contentType   string
		body          string
	}

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		received.method = request.Method
		received.query = request.URL.RawQuery
		received.authorization = request.Header.Get("Authorization")
		received.customHeader = request.Header.Get("X-Workspace")
		received.contentType = request.Header.Get("Content-Type")
		received.body = string(body)

		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	service := newTestService(t, fakeSource{
		request: domain.Request{
			Name:   "Create user",
			Method: domain.MethodPost,
			URL:    "{{baseUrl}}/users",
			Parameters: []domain.Parameter{
				{Name: "page", Value: "{{page}}", Enabled: true},
				{Name: "ignored", Value: "yes", Enabled: false},
			},
			Headers: []domain.Header{
				{Name: "X-Workspace", Value: "{{workspaceName}}", Enabled: true},
			},
			Authentication: &domain.Authentication{
				Type:  domain.AuthenticationBearer,
				Token: "{{token}}",
			},
			Body: &domain.Body{
				Type:    domain.BodyJSON,
				Content: `{"name":"{{userName}}"}`,
			},
		},
		layers: []map[string]string{
			{
				"baseUrl":       server.URL,
				"page":          "2",
				"workspaceName": "platform",
				"token":         "secret-token",
				"userName":      "Ada",
			},
		},
	})

	response, err := service.Send(t.TempDir(), "collections/platform/users/create.yaml", "development")
	if err != nil {
		t.Fatalf("send request: %v", err)
	}
	defer service.Close(response.ID)

	if received.method != http.MethodPost {
		t.Errorf("expected POST, got %s", received.method)
	}
	if received.query != "page=2" {
		t.Errorf("unexpected query %q", received.query)
	}
	if received.authorization != "Bearer secret-token" {
		t.Errorf("unexpected authorization %q", received.authorization)
	}
	if received.customHeader != "platform" {
		t.Errorf("unexpected custom header %q", received.customHeader)
	}
	if received.contentType != "application/json" {
		t.Errorf("unexpected content type %q", received.contentType)
	}
	if received.body != `{"name":"Ada"}` {
		t.Errorf("unexpected body %q", received.body)
	}

	if response.StatusCode != http.StatusOK {
		t.Errorf("expected 200, got %d", response.StatusCode)
	}
	if response.Encoding != "utf-8" {
		t.Errorf("expected utf-8 encoding, got %q", response.Encoding)
	}
	if !strings.Contains(response.Preview, `"ok":true`) {
		t.Errorf("unexpected preview %q", response.Preview)
	}
}

func TestSendUsesBasicAuthentication(t *testing.T) {
	var authorization string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		authorization = request.Header.Get("Authorization")
		writer.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	service := newTestService(t, fakeSource{
		request: domain.Request{
			Name:   "Basic",
			Method: domain.MethodGet,
			URL:    server.URL,
			Authentication: &domain.Authentication{
				Type:     domain.AuthenticationBasic,
				Username: "{{user}}",
				Password: "{{password}}",
			},
		},
		layers: []map[string]string{{"user": "ada", "password": "lovelace"}},
	})

	response, err := service.Send(t.TempDir(), "collections/basic.yaml", "")
	if err != nil {
		t.Fatalf("send request: %v", err)
	}
	defer service.Close(response.ID)

	expected := "Basic " + base64.StdEncoding.EncodeToString([]byte("ada:lovelace"))
	if authorization != expected {
		t.Errorf("unexpected authorization %q", authorization)
	}
}

func TestSendUsesEnvironmentAuthenticationType(t *testing.T) {
	var authorization string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		authorization = request.Header.Get("Authorization")
		writer.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	service := newTestService(t, fakeSource{
		request: domain.Request{
			Name:   "Switch",
			Method: domain.MethodGet,
			URL:    server.URL,
			Authentication: &domain.Authentication{
				Type:     domain.AuthenticationBasic,
				Username: "{{user}}",
				Password: "{{password}}",
				Token:    "{{token}}",
			},
		},
		layers: []map[string]string{{"authType": "bearer", "token": "environment-token"}},
	})

	response, err := service.Send(t.TempDir(), "collections/switch.yaml", "production")
	if err != nil {
		t.Fatalf("send request: %v", err)
	}
	defer service.Close(response.ID)

	if authorization != "Bearer environment-token" {
		t.Errorf("unexpected authorization %q", authorization)
	}
}

func TestSendUsesEnvironmentOAuth2GrantType(t *testing.T) {
	var authorization string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		authorization = request.Header.Get("Authorization")
		writer.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	provider := &fakeOAuth2Provider{token: "provider-token"}
	service := newTestService(t, fakeSource{
		request: domain.Request{
			Name:   "List users",
			Method: domain.MethodGet,
			URL:    server.URL,
			Authentication: &domain.Authentication{
				Type:             domain.AuthenticationOAuth2,
				GrantType:        domain.OAuth2GrantAuthorizationCode,
				AuthorizationURL: "{{authorizationUrl}}",
				TokenURL:         "{{tokenUrl}}",
				ClientID:         "{{clientId}}",
			},
		},
		layers: []map[string]string{{
			"authType":         "oauth2",
			"grantType":        "client_credential",
			"authorizationUrl": "https://example.com/authorize",
			"tokenUrl":         "https://example.com/token",
			"clientId":         "environment-client",
		}},
	})
	SetOAuth2Provider(service, provider)

	response, err := service.Send(t.TempDir(), "collections/users/list.yaml", "production")
	if err != nil {
		t.Fatalf("send request: %v", err)
	}
	defer service.Close(response.ID)

	if authorization != "Bearer provider-token" {
		t.Errorf("unexpected authorization %q", authorization)
	}
	if provider.authentication.GrantType != domain.OAuth2GrantClientCredentials {
		t.Errorf("expected the environment grant type, got %q", provider.authentication.GrantType)
	}
}

func TestSendRejectsUnknownEnvironmentAuthenticationType(t *testing.T) {
	service := newTestService(t, fakeSource{
		request: domain.Request{
			Name:           "Unknown",
			Method:         domain.MethodGet,
			URL:            "https://example.com",
			Authentication: &domain.Authentication{Type: domain.AuthenticationNone},
		},
		layers: []map[string]string{{"authType": "token"}},
	})

	_, err := service.Send(t.TempDir(), "collections/unknown.yaml", "production")
	if err == nil || !strings.Contains(err.Error(), "authType") {
		t.Fatalf("expected an error naming authType, got %v", err)
	}
}

func TestSendStoresLargeBodyAndReadsItInChunks(t *testing.T) {
	content := strings.Repeat("a", PreviewSize+250<<10)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = writer.Write([]byte(content))
	}))
	defer server.Close()

	service := newTestService(t, fakeSource{
		request: domain.Request{
			Name:   "Large",
			Method: domain.MethodGet,
			URL:    server.URL,
		},
	})

	response, err := service.Send(t.TempDir(), "collections/large.yaml", "")
	if err != nil {
		t.Fatalf("send request: %v", err)
	}
	defer service.Close(response.ID)

	if response.Size != int64(len(content)) {
		t.Errorf("expected size %d, got %d", len(content), response.Size)
	}
	if len(response.Preview) != PreviewSize {
		t.Errorf("expected preview of %d bytes, got %d", PreviewSize, len(response.Preview))
	}

	chunk, err := service.ReadChunk(response.ID, PreviewSize, 1024)
	if err != nil {
		t.Fatalf("read chunk: %v", err)
	}
	if len(chunk.Content) != 1024 {
		t.Errorf("expected 1024 bytes, got %d", len(chunk.Content))
	}
	if chunk.NextOffset != PreviewSize+1024 {
		t.Errorf("unexpected next offset %d", chunk.NextOffset)
	}
	if !chunk.HasMore {
		t.Error("expected more chunks")
	}

	lastChunk, err := service.ReadChunk(response.ID, response.Size-10, 1024)
	if err != nil {
		t.Fatalf("read last chunk: %v", err)
	}
	if lastChunk.HasMore {
		t.Error("expected the last chunk")
	}
	if lastChunk.NextOffset != response.Size {
		t.Errorf("unexpected final offset %d", lastChunk.NextOffset)
	}
}

func TestSendMeasuresTheBodyDownloadApartFromTheHeaders(t *testing.T) {
	const bodyDelay = 100 * time.Millisecond
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
		writer.(http.Flusher).Flush()
		time.Sleep(bodyDelay)
		_, _ = writer.Write([]byte("late"))
	}))
	defer server.Close()

	service := newTestService(t, fakeSource{
		request: domain.Request{Name: "Slow body", Method: domain.MethodGet, URL: server.URL},
	})

	response, err := service.Send(t.TempDir(), "collections/slow.yaml", "")
	if err != nil {
		t.Fatalf("send request: %v", err)
	}
	defer service.Close(response.ID)

	// The client may see the headers slightly after the server flushed them.
	if minimum := (bodyDelay / 2).Milliseconds(); response.DownloadMilliseconds < minimum {
		t.Errorf("expected a download of at least %d ms, got %d", minimum, response.DownloadMilliseconds)
	}
}

func TestSendEncodesBinaryResponseAsBase64(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/octet-stream")
		_, _ = writer.Write([]byte{0x00, 0x01, 0xff, 0xfe})
	}))
	defer server.Close()

	service := newTestService(t, fakeSource{
		request: domain.Request{Name: "Binary", Method: domain.MethodGet, URL: server.URL},
	})

	response, err := service.Send(t.TempDir(), "collections/binary.yaml", "")
	if err != nil {
		t.Fatalf("send request: %v", err)
	}
	defer service.Close(response.ID)

	if response.Encoding != "base64" {
		t.Fatalf("expected base64 encoding, got %q", response.Encoding)
	}

	decoded, err := base64.StdEncoding.DecodeString(response.Preview)
	if err != nil {
		t.Fatalf("decode preview: %v", err)
	}
	if len(decoded) != 4 || decoded[0] != 0x00 || decoded[3] != 0xfe {
		t.Errorf("unexpected binary preview %v", decoded)
	}
}

func TestSendReportsMissingVariables(t *testing.T) {
	service := newTestService(t, fakeSource{
		request: domain.Request{
			Name:   "Missing",
			Method: domain.MethodGet,
			URL:    "https://example.com/{{missingVariable}}",
		},
	})

	_, err := service.Send(t.TempDir(), "collections/missing.yaml", "")
	if err == nil {
		t.Fatal("expected an error")
	}

	var missingError *variables.MissingVariablesError
	if !errors.As(err, &missingError) {
		t.Fatalf("expected MissingVariablesError, got %v", err)
	}
}

func TestSendRejectsUnsupportedBodyTypes(t *testing.T) {
	service := newTestService(t, fakeSource{
		request: domain.Request{
			Name:   "Multipart",
			Method: domain.MethodPost,
			URL:    "https://example.com",
			Body:   &domain.Body{Type: domain.BodyMultipart},
		},
	})

	_, err := service.Send(t.TempDir(), "collections/multipart.yaml", "")
	if !errors.Is(err, ErrUnsupportedBody) {
		t.Fatalf("expected ErrUnsupportedBody, got %v", err)
	}
}

func TestCloseRemovesStoredResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		_, _ = writer.Write([]byte("content"))
	}))
	defer server.Close()

	service := newTestService(t, fakeSource{
		request: domain.Request{Name: "Close", Method: domain.MethodGet, URL: server.URL},
	})

	response, err := service.Send(t.TempDir(), "collections/close.yaml", "")
	if err != nil {
		t.Fatalf("send request: %v", err)
	}

	if err := service.Close(response.ID); err != nil {
		t.Fatalf("close response: %v", err)
	}
	if _, err := service.ReadChunk(response.ID, 0, 10); !errors.Is(err, ErrResponseNotFound) {
		t.Fatalf("expected ErrResponseNotFound, got %v", err)
	}
}

type fakeRecorder struct {
	entries []domain.HistoryEntry
	err     error
}

func (recorder *fakeRecorder) Record(_ string, entry domain.HistoryEntry) error {
	recorder.entries = append(recorder.entries, entry)
	return recorder.err
}

func TestSendRecordsHistory(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "text/plain")
		_, _ = writer.Write([]byte("hello"))
	}))
	defer server.Close()

	responseStore, err := newStoreAt(t.TempDir())
	if err != nil {
		t.Fatalf("create response store: %v", err)
	}

	recorder := &fakeRecorder{}
	service := newServiceWithStore(fakeSource{
		request: domain.Request{
			Name:   "List users",
			Method: domain.MethodGet,
			URL:    server.URL + "/users",
		},
	}, responseStore, recorder)

	response, err := service.Send(t.TempDir(), "collections/users/list.yaml", "development")
	if err != nil {
		t.Fatalf("send request: %v", err)
	}
	defer service.Close(response.ID)

	if len(recorder.entries) != 1 {
		t.Fatalf("expected one history entry, got %d", len(recorder.entries))
	}

	entry := recorder.entries[0]
	if entry.RequestPath != "collections/users/list.yaml" || entry.RequestName != "List users" {
		t.Errorf("unexpected history entry: %+v", entry)
	}
	if entry.StatusCode != http.StatusOK || entry.Environment != "development" {
		t.Errorf("unexpected history metadata: %+v", entry)
	}
	if entry.SizeBytes != int64(len("hello")) {
		t.Errorf("unexpected size %d", entry.SizeBytes)
	}
}

func TestSendRecordsTheExchangeWithoutCredentials(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.Header().Set("Set-Cookie", "session=secret")
		writer.WriteHeader(http.StatusCreated)
		_, _ = writer.Write([]byte(`{"id":7}`))
	}))
	defer server.Close()

	responseStore, err := newStoreAt(t.TempDir())
	if err != nil {
		t.Fatalf("create response store: %v", err)
	}

	recorder := &fakeRecorder{}
	service := newServiceWithStore(fakeSource{
		request: domain.Request{
			Name:    "Create order",
			Method:  domain.MethodPost,
			URL:     server.URL + "/orders?customer={{customer}}",
			Headers: []domain.Header{{Name: "X-Trace", Value: "abc", Enabled: true}},
			Body:    &domain.Body{Type: domain.BodyJSON, Content: `{"amount":{{amount}}}`},
			Authentication: &domain.Authentication{
				Type:  domain.AuthenticationBearer,
				Token: "{{token}}",
			},
		},
		layers: []map[string]string{{"customer": "42", "amount": "10", "token": "top-secret"}},
	}, responseStore, recorder)

	response, err := service.Send(t.TempDir(), "collections/shop/create.yaml", "")
	if err != nil {
		t.Fatalf("send request: %v", err)
	}
	defer service.Close(response.ID)

	entry := recorder.entries[0]
	if entry.Method != "POST" || entry.URL != server.URL+"/orders?customer=42" {
		t.Errorf("the history must keep the resolved request line, got %s %s", entry.Method, entry.URL)
	}
	exchange := entry.Exchange
	if exchange == nil {
		t.Fatal("expected the exchange to be recorded")
	}
	if exchange.RequestBody != `{"amount":10}` || exchange.ResponseBody != `{"id":7}` {
		t.Errorf("unexpected bodies: %q / %q", exchange.RequestBody, exchange.ResponseBody)
	}
	if exchange.RequestHeaders["X-Trace"][0] != "abc" {
		t.Errorf("unexpected request headers: %v", exchange.RequestHeaders)
	}
	if got := exchange.RequestHeaders["Authorization"][0]; got != "Bearer •••" {
		t.Errorf("the token must be redacted, got %q", got)
	}
	if got := exchange.ResponseHeaders["Set-Cookie"][0]; got != "•••" {
		t.Errorf("cookies must be redacted, got %q", got)
	}
}

type fakeOAuth2Provider struct {
	token          string
	err            error
	calls          int
	authentication domain.Authentication
	layers         []map[string]string
}

func (provider *fakeOAuth2Provider) AccessToken(
	_ string,
	_ string,
	_ string,
	authentication domain.Authentication,
	layers []map[string]string,
) (string, error) {
	provider.calls++
	provider.authentication = authentication
	provider.layers = layers
	return provider.token, provider.err
}

func TestSendUsesOAuth2Provider(t *testing.T) {
	var authorization string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		authorization = request.Header.Get("Authorization")
		_, _ = writer.Write([]byte("ok"))
	}))
	defer server.Close()

	provider := &fakeOAuth2Provider{token: "provider-token"}
	service := newTestService(t, fakeSource{
		request: domain.Request{
			Name:   "List users",
			Method: domain.MethodGet,
			URL:    server.URL,
			Authentication: &domain.Authentication{
				Type:      domain.AuthenticationOAuth2,
				GrantType: domain.OAuth2GrantClientCredentials,
				ClientID:  "client-id",
				TokenURL:  "https://example.com/token",
			},
		},
	})
	SetOAuth2Provider(service, provider)

	response, err := service.Send(t.TempDir(), "collections/users/list.yaml", "development")
	if err != nil {
		t.Fatalf("send request: %v", err)
	}
	defer service.Close(response.ID)

	if authorization != "Bearer provider-token" {
		t.Errorf("unexpected authorization %q", authorization)
	}
	if provider.calls != 1 {
		t.Errorf("expected one provider call, got %d", provider.calls)
	}
	if provider.authentication.GrantType != domain.OAuth2GrantClientCredentials {
		t.Errorf("unexpected authentication: %+v", provider.authentication)
	}
}

func TestSendRequiresOAuth2ProviderForGrant(t *testing.T) {
	service := newTestService(t, fakeSource{
		request: domain.Request{
			Name:   "List users",
			Method: domain.MethodGet,
			URL:    "https://example.com",
			Authentication: &domain.Authentication{
				Type:      domain.AuthenticationOAuth2,
				GrantType: domain.OAuth2GrantClientCredentials,
				ClientID:  "client-id",
				TokenURL:  "https://example.com/token",
			},
		},
	})

	_, err := service.Send(t.TempDir(), "collections/users/list.yaml", "")
	if !errors.Is(err, ErrOAuth2AuthorizationRequired) {
		t.Fatalf("expected ErrOAuth2AuthorizationRequired, got %v", err)
	}
}

type fakeScriptRunner struct {
	preRequestCalls   int
	postResponseCalls int
	preVariables      map[string]string
	postResponse      domain.ScriptResponse
}

func (runner *fakeScriptRunner) BeforeRequest(
	_ string,
	request *domain.Request,
	variables map[string]string,
	_ domain.EnvironmentResolver,
	_ domain.ScriptRequestExecutor,
	_ *domain.ScriptSecrets,
) domain.ScriptOutcome {
	runner.preRequestCalls++
	variables["scriptValue"] = "from-script"
	runner.preVariables = variables
	request.Headers = append(request.Headers, domain.Header{
		Name:    "X-Script",
		Value:   "yes",
		Enabled: true,
	})

	return domain.ScriptOutcome{
		Logs:  []string{"preparing request"},
		Tests: []domain.ScriptTest{{Name: "pre test", Passed: true}},
	}
}

func (runner *fakeScriptRunner) AfterResponse(
	_ string,
	_ domain.Request,
	response domain.ScriptResponse,
	_ map[string]string,
	_ domain.EnvironmentResolver,
	_ *domain.ScriptSecrets,
) domain.ScriptOutcome {
	runner.postResponseCalls++
	runner.postResponse = response

	return domain.ScriptOutcome{
		Logs:  []string{"received response"},
		Tests: []domain.ScriptTest{{Name: "post test", Passed: true}},
	}
}

func TestSendRunsRequestScripts(t *testing.T) {
	var receivedPath string
	var receivedHeader string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		receivedPath = request.URL.Path
		receivedHeader = request.Header.Get("X-Script")
		_, _ = writer.Write([]byte("hello from the server"))
	}))
	defer server.Close()

	runner := &fakeScriptRunner{}
	service := newTestService(t, fakeSource{
		request: domain.Request{
			Name:   "List users",
			Method: domain.MethodGet,
			URL:    server.URL + "/{{scriptValue}}",
			Scripts: &domain.Scripts{
				PreRequest:   "request.headers['X-Script'] = 'yes'",
				PostResponse: "awake.log(response.body)",
			},
		},
	})
	SetScriptRunner(service, runner)

	response, err := service.Send(t.TempDir(), "collections/users/list.yaml", "")
	if err != nil {
		t.Fatalf("send request: %v", err)
	}
	defer service.Close(response.ID)

	if runner.preRequestCalls != 1 {
		t.Errorf("expected one pre-request script, got %d", runner.preRequestCalls)
	}
	if runner.postResponseCalls != 1 {
		t.Errorf("expected one post-response script, got %d", runner.postResponseCalls)
	}
	if receivedPath != "/from-script" {
		t.Errorf("unexpected path: %q", receivedPath)
	}
	if receivedHeader != "yes" {
		t.Errorf("unexpected script header: %q", receivedHeader)
	}
	if response.PreRequestOutcome.Logs[0] != "preparing request" {
		t.Errorf("unexpected pre-request outcome: %+v", response.PreRequestOutcome)
	}
	if response.PostResponseOutcome.Tests[0].Name != "post test" {
		t.Errorf("unexpected post-response outcome: %+v", response.PostResponseOutcome)
	}
	if runner.postResponse.Body != "hello from the server" {
		t.Errorf("unexpected response preview: %q", runner.postResponse.Body)
	}
}

func TestSendSkipsScriptsWhenTheyAreEmpty(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		_, _ = writer.Write([]byte("ok"))
	}))
	defer server.Close()

	runner := &fakeScriptRunner{}
	service := newTestService(t, fakeSource{
		request: domain.Request{
			Name:   "List users",
			Method: domain.MethodGet,
			URL:    server.URL,
			Scripts: &domain.Scripts{
				PreRequest:   "  ",
				PostResponse: "",
			},
		},
	})
	SetScriptRunner(service, runner)

	response, err := service.Send(t.TempDir(), "collections/users/list.yaml", "")
	if err != nil {
		t.Fatalf("send request: %v", err)
	}
	defer service.Close(response.ID)

	if runner.preRequestCalls != 0 || runner.postResponseCalls != 0 {
		t.Errorf("expected no script calls, got %d and %d", runner.preRequestCalls, runner.postResponseCalls)
	}
}

type environmentScriptRunner struct {
	fakeScriptRunner
}

func (runner *environmentScriptRunner) AfterResponse(
	_ string,
	_ domain.Request,
	_ domain.ScriptResponse,
	_ map[string]string,
	_ domain.EnvironmentResolver,
	_ *domain.ScriptSecrets,
) domain.ScriptOutcome {
	return domain.ScriptOutcome{EnvironmentChanges: []domain.EnvironmentChange{{Name: "token", Value: "abc"}}}
}

type fakeEnvironmentWriter struct {
	environmentFileName string
	changes             []domain.EnvironmentChange
}

func (writer *fakeEnvironmentWriter) ResolveEnvironmentName(_ string, _ string, name string) (string, string, error) {
	return name, name, nil
}

func (writer *fakeEnvironmentWriter) ApplyEnvironmentChanges(_ string, _ string, environmentFileName string, changes []domain.EnvironmentChange) error {
	writer.environmentFileName = environmentFileName
	writer.changes = changes
	return nil
}

type collectionScriptRunner struct {
	fakeScriptRunner
}

func (runner *collectionScriptRunner) AfterResponse(
	_ string,
	_ domain.Request,
	_ domain.ScriptResponse,
	_ map[string]string,
	_ domain.EnvironmentResolver,
	_ *domain.ScriptSecrets,
) domain.ScriptOutcome {
	return domain.ScriptOutcome{CollectionChanges: []domain.CollectionChange{{Name: "cookies", Value: "a=1; b=2"}}}
}

type failingCollectionWriter struct{}

func (failingCollectionWriter) ApplyCollectionChanges(_ string, _ string, _ []domain.CollectionChange) error {
	return errors.New("no settings to write to")
}

type fakeCollectionWriter struct {
	requestPath string
	changes     []domain.CollectionChange
}

func (writer *fakeCollectionWriter) ApplyCollectionChanges(_ string, requestPath string, changes []domain.CollectionChange) error {
	writer.requestPath = requestPath
	writer.changes = changes
	return nil
}

func TestSendSavesScriptCollectionChanges(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		_, _ = writer.Write([]byte("ok"))
	}))
	defer server.Close()

	request := domain.Request{
		Method:  domain.MethodGet,
		URL:     server.URL,
		Scripts: &domain.Scripts{PostResponse: "awake.collection.setVariable('cookies', 'a=1; b=2')"},
	}

	service := newTestService(t, fakeSource{request: request})
	SetScriptRunner(service, &collectionScriptRunner{})
	writer := &fakeCollectionWriter{}
	SetCollectionWriter(service, writer)

	response, err := service.Send(t.TempDir(), "collections/users/list.yaml", "")
	if err != nil {
		t.Fatalf("send request: %v", err)
	}
	service.Close(response.ID)

	if writer.requestPath != "collections/users/list.yaml" || len(writer.changes) != 1 || writer.changes[0].Name != "cookies" {
		t.Errorf("unexpected saved changes: %+v", writer)
	}
	if response.PostResponseOutcome.CollectionError != "" {
		t.Errorf("unexpected collection error: %s", response.PostResponseOutcome.CollectionError)
	}
}

func TestSendReportsCollectionWriteFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		_, _ = writer.Write([]byte("ok"))
	}))
	defer server.Close()

	request := domain.Request{
		Method:  domain.MethodGet,
		URL:     server.URL,
		Scripts: &domain.Scripts{PostResponse: "awake.collection.setVariable('cookies', 'a=1')"},
	}

	service := newTestService(t, fakeSource{request: request})
	SetScriptRunner(service, &collectionScriptRunner{})
	SetCollectionWriter(service, failingCollectionWriter{})

	response, err := service.Send(t.TempDir(), "collections/users/list.yaml", "")
	if err != nil {
		t.Fatalf("send request: %v", err)
	}
	service.Close(response.ID)

	if response.PostResponseOutcome.CollectionError != "no settings to write to" {
		t.Errorf("unexpected collection error: %s", response.PostResponseOutcome.CollectionError)
	}
}

func TestSendSavesScriptEnvironmentChanges(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		_, _ = writer.Write([]byte("ok"))
	}))
	defer server.Close()

	request := domain.Request{
		Method:  domain.MethodGet,
		URL:     server.URL,
		Scripts: &domain.Scripts{PostResponse: "awake.environment.set('token', 'abc')"},
	}

	for _, environmentFileName := range []string{"development", ""} {
		service := newTestService(t, fakeSource{request: request})
		SetScriptRunner(service, &environmentScriptRunner{})
		writer := &fakeEnvironmentWriter{}
		SetEnvironmentWriter(service, writer)

		response, err := service.Send(t.TempDir(), "collections/users/list.yaml", environmentFileName)
		if err != nil {
			t.Fatalf("send request: %v", err)
		}
		service.Close(response.ID)

		if environmentFileName == "" {
			if writer.changes != nil || response.PostResponseOutcome.EnvironmentError != noEnvironmentMessage {
				t.Errorf("expected the changes to be refused without an environment: %+v", response.PostResponseOutcome)
			}
			continue
		}
		if writer.environmentFileName != "development" || len(writer.changes) != 1 || writer.changes[0].Value != "abc" {
			t.Errorf("unexpected saved changes: %+v", writer)
		}
		if response.PostResponseOutcome.EnvironmentError != "" {
			t.Errorf("unexpected environment error: %s", response.PostResponseOutcome.EnvironmentError)
		}
	}
}

func newTestService(t *testing.T, source Source) *Service {
	t.Helper()

	responseStore, err := newStoreAt(t.TempDir())
	if err != nil {
		t.Fatalf("create response store: %v", err)
	}

	return newServiceWithStore(source, responseStore, nil)
}

type rotatingProvider struct {
	tokens  []string
	expired int
}

func (provider *rotatingProvider) AccessToken(_ string, _ string, _ string, _ domain.Authentication, _ []map[string]string) (string, error) {
	return provider.tokens[provider.expired], nil
}

func (provider *rotatingProvider) ExpireAccessToken(_ string, _ string, _ string) {
	provider.expired++
}

func TestSendRetriesOnceWithAFreshTokenAfterA401(t *testing.T) {
	var seen []string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		seen = append(seen, request.Header.Get("Authorization"))
		if request.Header.Get("Authorization") != "Bearer fresh" {
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = writer.Write([]byte("ok"))
	}))
	defer server.Close()

	service := newTestService(t, fakeSource{request: domain.Request{
		Name:   "Me",
		Method: domain.MethodGet,
		URL:    server.URL,
		Authentication: &domain.Authentication{
			Type:      domain.AuthenticationOAuth2,
			GrantType: domain.OAuth2GrantClientCredentials,
			TokenURL:  "https://identity.example.com/token",
			ClientID:  "client",
		},
	}})
	provider := &rotatingProvider{tokens: []string{"revoked", "fresh"}}
	SetOAuth2Provider(service, provider)

	response, err := service.Send(t.TempDir(), "collections/a/me.yaml", "")
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	defer service.Close(response.ID)

	if response.StatusCode != http.StatusOK {
		t.Fatalf("expected the retry to succeed, got %d", response.StatusCode)
	}
	if len(seen) != 2 || seen[0] != "Bearer revoked" || seen[1] != "Bearer fresh" {
		t.Fatalf("expected one retry with the fresh token, got %v", seen)
	}
}

func TestSendEncodesFormFieldsAfterResolvingVariables(t *testing.T) {
	var received string
	var contentType string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		content, _ := io.ReadAll(request.Body)
		received = string(content)
		contentType = request.Header.Get("Content-Type")
	}))
	defer server.Close()

	service := newTestService(t, fakeSource{
		request: domain.Request{
			Name:   "Create article",
			Method: domain.MethodPost,
			URL:    server.URL,
			Body: &domain.Body{Type: domain.BodyFormURLEncoded, Fields: []domain.Parameter{
				{Name: "title", Value: "{{title}}", Enabled: true},
				{Name: "draft", Value: "yes", Enabled: false},
				{Name: "tags", Value: "foo,bar", Enabled: true},
			}},
		},
		layers: []map[string]string{{"title": "a&b=c d"}},
	})

	response, err := service.Send(t.TempDir(), "collections/cms/create.yaml", "")
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	defer service.Close(response.ID)

	if received != "title=a%26b%3Dc+d&tags=foo%2Cbar" {
		t.Errorf("unexpected form: %q", received)
	}
	if contentType != "application/x-www-form-urlencoded" {
		t.Errorf("unexpected content type: %q", contentType)
	}
}

func TestSendFillsPathParameters(t *testing.T) {
	var receivedPath string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		receivedPath = request.URL.EscapedPath() + "?" + request.URL.RawQuery
	}))
	defer server.Close()

	request := domain.Request{
		Name:           "Publish article",
		Method:         domain.MethodPost,
		URL:            "{{base_url}}/api/articles/:articleId/publish?query=:todoId",
		PathParameters: []domain.PathParameter{{Name: "articleId", Value: "{{article}}"}, {Name: "todoId", Value: "a&b=c d"}},
		Parameters:     []domain.Parameter{{Name: "notify", Value: "true", Enabled: true}},
	}
	layers := []map[string]string{{"base_url": server.URL, "article": "a/b c"}}

	service := newTestService(t, fakeSource{request: request, layers: layers})
	response, err := service.Send(t.TempDir(), "collections/cms/publish.yaml", "")
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	defer service.Close(response.ID)

	if receivedPath != "/api/articles/a%2Fb%20c/publish?notify=true&query=a%26b%3Dc+d" {
		t.Errorf("unexpected path: %q", receivedPath)
	}

	request.PathParameters = nil
	missing := newTestService(t, fakeSource{request: request, layers: layers})
	if _, err := missing.Send(t.TempDir(), "collections/cms/publish.yaml", ""); !errors.Is(err, ErrMissingPathParameter) {
		t.Errorf("expected ErrMissingPathParameter, got %v", err)
	}
}

// routingSource returns the request matching the path, so a test can make one
// request run another through its pre-request script.
type routingSource struct {
	requests map[string]domain.Request
}

func (source routingSource) LoadRequest(_ string, requestPath string) (domain.Request, error) {
	request, found := source.requests[requestPath]
	if !found {
		return domain.Request{}, errors.New("request not found: " + requestPath)
	}
	return request, nil
}

func (source routingSource) LoadVariableLayers(_ string, _ string, _ string) ([]variables.Layer, error) {
	return nil, nil
}

func TestScriptsRunAnotherRequestWithoutRecordingIt(t *testing.T) {
	var loginCalls, dataCalls int
	var authorization string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/login":
			loginCalls++
			writer.Header().Set("Content-Type", "application/json")
			_, _ = writer.Write([]byte(`{"access_token":"abc"}`))
		case "/data":
			dataCalls++
			authorization = request.Header.Get("Authorization")
			_, _ = writer.Write([]byte("ok"))
		}
	}))
	defer server.Close()

	source := routingSource{requests: map[string]domain.Request{
		"collections/main.yaml": {
			Name:   "Main",
			Method: domain.MethodGet,
			URL:    server.URL + "/data",
			Scripts: &domain.Scripts{PreRequest: `
				const login = awake.runRequest("collections/auth/login.yaml", { timeout: 5000 });
				request.headers["Authorization"] = "Bearer " + login.json().access_token;
			`},
		},
		"collections/auth/login.yaml": {
			Name:   "Login",
			Method: domain.MethodPost,
			URL:    server.URL + "/login",
			Scripts: &domain.Scripts{
				PostResponse: "awake.test('logged in', response.status === 200);",
			},
		},
	}}

	responseStore, err := newStoreAt(t.TempDir())
	if err != nil {
		t.Fatalf("create response store: %v", err)
	}
	recorder := &fakeRecorder{}
	service := newServiceWithStore(source, responseStore, recorder)
	SetScriptRunner(service, scripts.NewRunner())

	response, err := service.Send(t.TempDir(), "collections/main.yaml", "")
	if err != nil {
		t.Fatalf("send request: %v", err)
	}
	defer service.Close(response.ID)

	if response.PreRequestOutcome.Error != "" {
		t.Fatalf("unexpected pre-request error: %s", response.PreRequestOutcome.Error)
	}
	if loginCalls != 1 || dataCalls != 1 {
		t.Errorf("unexpected calls: login=%d data=%d", loginCalls, dataCalls)
	}
	if authorization != "Bearer abc" {
		t.Errorf("unexpected authorization: %q", authorization)
	}
	if len(recorder.entries) != 1 || recorder.entries[0].RequestPath != "collections/main.yaml" {
		t.Errorf("only the sent request belongs to the history: %+v", recorder.entries)
	}
}

func TestScriptsRefuseToRunTheRequestTheyAreIn(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		_, _ = writer.Write([]byte("ok"))
	}))
	defer server.Close()

	source := routingSource{requests: map[string]domain.Request{
		"collections/main.yaml": {
			Name:    "Main",
			Method:  domain.MethodGet,
			URL:     server.URL,
			Scripts: &domain.Scripts{PreRequest: `awake.runRequest("collections/main.yaml");`},
		},
	}}

	service := newTestService(t, source)
	SetScriptRunner(service, scripts.NewRunner())

	response, err := service.Send(t.TempDir(), "collections/main.yaml", "")
	if err != nil {
		t.Fatalf("send request: %v", err)
	}
	defer service.Close(response.ID)

	if !strings.Contains(response.PreRequestOutcome.Error, "already running") {
		t.Errorf("expected the cycle to be refused, got %q", response.PreRequestOutcome.Error)
	}
}

func TestScriptsBoundTheNestedRequestTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		time.Sleep(300 * time.Millisecond)
		_, _ = writer.Write([]byte("slow"))
	}))
	defer server.Close()

	source := routingSource{requests: map[string]domain.Request{
		"collections/main.yaml": {
			Name:    "Main",
			Method:  domain.MethodGet,
			URL:     server.URL,
			Scripts: &domain.Scripts{PreRequest: `awake.runRequest("collections/login.yaml", { timeout: 30 });`},
		},
		"collections/login.yaml": {Name: "Login", Method: domain.MethodPost, URL: server.URL},
	}}

	service := newTestService(t, source)
	SetScriptRunner(service, scripts.NewRunner())

	response, err := service.Send(t.TempDir(), "collections/main.yaml", "")
	if err != nil {
		t.Fatalf("send request: %v", err)
	}
	defer service.Close(response.ID)

	if !strings.Contains(response.PreRequestOutcome.Error, "context deadline exceeded") {
		t.Errorf("expected the nested request to time out, got %q", response.PreRequestOutcome.Error)
	}
}
