package interop

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/awake-client/awake/src/domain"
)

const yaakExport = `{
  "yaakVersion": "2026.1.0", "yaakSchema": 4, "timestamp": "2026-12-01T10:00:00",
  "resources": {
    "workspaces": [{"model": "workspace", "id": "wk_1", "name": "Shop", "description": "The shop",
      "headers": [{"name": "X-Team", "value": "web"}],
      "authenticationType": "bearer", "authentication": {"token": "${[ api-token ]}"}}],
    "environments": [
      {"model": "environment", "id": "ev_0", "workspaceId": "wk_1", "name": "Global Variables", "parentModel": "workspace", "parentId": null,
       "variables": [{"name": "host", "value": "localhost"}, {"name": "base_url", "value": "https://${[ host ]}/v1"},
                     {"name": "api-token", "value": "${[ secure(value='YENC_abc') ]}"}, {"name": "old", "value": "x", "enabled": false}]},
      {"model": "environment", "id": "ev_1", "workspaceId": "wk_1", "name": "Production", "parentModel": "environment", "parentId": null,
       "variables": [{"name": "host", "value": "shop.test"}]},
      {"model": "environment", "id": "ev_2", "workspaceId": "wk_1", "name": "Folder Environment", "parentModel": "folder", "parentId": "fl_1",
       "variables": [{"name": "page", "value": "1"}]}],
    "folders": [{"model": "folder", "id": "fl_1", "workspaceId": "wk_1", "folderId": null, "name": "Orders & co", "description": "All orders",
      "authenticationType": "basic", "authentication": {"username": "ada", "password": "${[ 1password.item(vault='hidden') ]}"},
      "headers": [{"name": "X-Folder", "value": "1", "enabled": false}]}],
    "httpRequests": [
      {"model": "http_request", "id": "rq_2", "workspaceId": "wk_1", "folderId": null, "name": "Second", "sortPriority": 2, "method": "GET", "url": "shop.dev/ping"},
      {"model": "http_request", "id": "rq_1", "workspaceId": "wk_1", "folderId": null, "name": "First", "sortPriority": 1, "method": "post",
       "url": "${[ base_url ]}/orders/:order-id/:order-idx",
       "urlParameters": [{"name": ":order-id", "value": "${[uuid.v4()]}"}, {"name": "page", "value": "${[ page ]}", "enabled": false}, {"name": ":other", "value": "1"}],
       "headers": [{"name": "Content-Type", "value": "application/json"}, {"name": "", "value": ""}],
       "bodyType": "application/json", "body": {"text": "{\"at\": \"${[ timestamp.unix(date='') ]}\", \"quoted\": \"${[ hash.md5(input='a]}b') ]}\"}"},
       "authenticationType": "none", "authentication": {}},
      {"model": "http_request", "id": "rq_3", "workspaceId": "wk_1", "folderId": "fl_1", "name": "", "method": "POST", "url": "https://shop.test/graphql",
       "bodyType": "graphql", "body": {"query": "{ a < b }", "variables": "{\"id\": 1}"}},
      {"model": "http_request", "id": "rq_4", "workspaceId": "wk_1", "folderId": "fl_1", "name": "Upload", "method": "POST", "url": "https://shop.test/upload",
       "headers": [{"name": "Content-Type", "value": "multipart/form-data"}],
       "bodyType": "multipart/form-data", "body": {"form": [{"name": "a", "value": "1", "enabled": false}, {"name": "f", "file": "/tmp/a.png"}]},
       "authenticationType": "oauth2", "authentication": {"grantType": "authorization_code", "clientId": "only"}},
      {"model": "http_request", "id": "rq_5", "workspaceId": "wk_other", "folderId": null, "name": "Elsewhere", "method": "GET", "url": "https://x.test"}],
    "websocketRequests": [{"model": "websocket_request", "id": "wr_1", "workspaceId": "wk_1", "folderId": null, "name": "Live", "sortPriority": 3, "url": "wss://shop.test/live", "message": "hi"}],
    "grpcRequests": [{"model": "grpc_request", "id": "gr_1", "workspaceId": "wk_1", "name": "Grpc", "url": "x"}]
  }
}`

func TestReadYaak(t *testing.T) {
	collections, err := ReadYaak([]byte(yaakExport))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(collections) != 1 {
		t.Fatalf("expected one collection, got %d", len(collections))
	}
	shop := collections[0]

	if shop.Name != "Shop" || shop.Documentation != "The shop" || shop.Authentication.Token != "{{api_token}}" ||
		!reflect.DeepEqual(shop.Headers, []domain.Header{{Name: "X-Team", Value: "web", Enabled: true}}) {
		t.Errorf("unexpected collection: %+v", shop)
	}
	if expected := map[string]string{"host": "localhost", "base_url": "https://localhost/v1"}; !reflect.DeepEqual(shop.Variables, expected) {
		t.Errorf("unexpected variables: %v", shop.Variables)
	}
	// Awake does not resolve a variable inside another one, so the shared URL
	// follows the host of the environment.
	expectedEnvironments := []Environment{{
		Name:            "Production",
		Variables:       map[string]string{"host": "shop.test", "base_url": "https://shop.test/v1"},
		SecretVariables: []string{"api_token"},
	}}
	if !reflect.DeepEqual(shop.Environments, expectedEnvironments) {
		t.Errorf("unexpected environments: %+v", shop.Environments)
	}

	names := []string{}
	for _, request := range shop.Requests {
		names = append(names, request.Name)
	}
	if !slices.Equal(names, []string{"First", "Second", "Live"}) {
		t.Fatalf("unexpected requests: %v", names)
	}
	first := shop.Requests[0].Request
	if first.URL != "{{base_url}}/orders/:order_id/:order-idx" || first.Method != "POST" ||
		first.Authentication.Type != domain.AuthenticationNone || len(first.Headers) != 1 {
		t.Errorf("unexpected request: %+v", first)
	}
	if !reflect.DeepEqual(first.PathParameters, []domain.PathParameter{{Name: "order_id", Value: "{{$uuid}}"}}) ||
		!reflect.DeepEqual(first.Parameters, []domain.Parameter{{Name: "page", Value: "{{page}}"}, {Name: ":other", Value: "1", Enabled: true}}) {
		t.Errorf("unexpected parameters: %+v %+v", first.PathParameters, first.Parameters)
	}
	if first.Body.Type != domain.BodyJSON || first.Body.Content != `{"at": "{{$timestamp}}", "quoted": "${[ hash.md5(input='a]}b') ]}"}` {
		t.Errorf("unexpected body: %+v", first.Body)
	}
	if second := shop.Requests[1].Request; second.URL != "https://shop.dev/ping" || second.Authentication.Type != domain.AuthenticationInherit {
		t.Errorf("unexpected request: %+v", second)
	}
	if live := shop.Requests[2].Request; live.Protocol != domain.ProtocolWebSocket || live.URL != "wss://shop.test/live" {
		t.Errorf("unexpected WebSocket request: %+v", live)
	}

	folder := shop.Folders[0]
	if folder.Name != "Orders & co" || folder.Documentation != "All orders" || folder.Variables["page"] != "1" ||
		folder.Authentication.Username != "ada" || folder.Headers[0].Enabled {
		t.Errorf("unexpected folder: %+v", folder)
	}
	graph := folder.Requests[0]
	if graph.Name != "https://shop.test/graphql" || graph.Request.Body.Content != "{\n  \"query\": \"{ a < b }\",\n  \"variables\": {\n    \"id\": 1\n  }\n}" {
		t.Errorf("unexpected GraphQL request: %+v %+v", graph, graph.Request.Body)
	}
	upload := folder.Requests[1].Request
	if len(upload.Headers) != 0 || upload.Authentication.Type != domain.AuthenticationNone ||
		!reflect.DeepEqual(upload.Body.Fields, []domain.Parameter{{Name: "a", Value: "1"}, {Name: "f", Value: "/tmp/a.png", Enabled: true}}) {
		t.Errorf("unexpected upload: %+v %+v", upload, upload.Body)
	}

	warnings := strings.Join(shop.Warnings, "\n")
	for _, expected := range []string{"hash.md5(…)", "1password.item(…)", "gRPC", `"api-token" renamed to api_token`, "sends a file", "OAuth 2 settings are incomplete", "messages of a WebSocket"} {
		if !strings.Contains(warnings, expected) {
			t.Errorf("expected a warning about %q in:\n%s", expected, warnings)
		}
	}
	if strings.Contains(warnings, "hidden") {
		t.Errorf("warnings must not repeat arguments:\n%s", warnings)
	}
}

func TestReadYaakEarlierSchemas(t *testing.T) {
	cases := map[string]string{
		"1, requests and workspace variables": `{"yaakSchema": 1, "resources": {
			"workspaces": [{"id": "w", "name": "A", "variables": [{"name": "host", "value": "h"}]}],
			"environments": [{"id": "e", "workspaceId": "w", "name": "Dev", "variables": []}],
			"requests": [{"workspaceId": "w", "name": "R", "method": "GET", "url": "http://h"}]}}`,
		"3, environmentId": `{"yaakSchema": 3, "resources": {
			"workspaces": [{"id": "w", "name": "A"}],
			"environments": [{"id": "b", "workspaceId": "w", "name": "Base", "environmentId": null, "variables": [{"name": "host", "value": "h"}]},
				{"id": "e", "workspaceId": "w", "name": "Dev", "environmentId": "b", "variables": []}],
			"httpRequests": [{"workspaceId": "w", "name": "R", "method": "GET", "url": "http://h"}]}}`,
		"4, base": `{"yaakSchema": 4, "resources": {
			"workspaces": [{"id": "w", "name": "A"}],
			"environments": [{"id": "b", "workspaceId": "w", "name": "Base", "base": true, "variables": [{"name": "host", "value": "h"}]},
				{"id": "e", "workspaceId": "w", "name": "Dev", "base": false, "variables": []}],
			"httpRequests": [{"workspaceId": "w", "name": "R", "method": "GET", "url": "http://h"}]}}`,
	}
	for name, document := range cases {
		t.Run(name, func(t *testing.T) {
			collections, err := ReadYaak([]byte(document))
			if err != nil {
				t.Fatalf("read: %v", err)
			}
			collection := collections[0]
			if collection.Variables["host"] != "h" || len(collection.Requests) != 1 ||
				len(collection.Environments) != 1 || collection.Environments[0].Name != "Dev" {
				t.Errorf("unexpected collection: %+v", collection)
			}
		})
	}
	if _, err := ReadYaak([]byte(`{"openapi": "3.1.0"}`)); err == nil {
		t.Error("a document of another application must be refused")
	}
}

func TestReadYaakKeepsSecretsWithoutAnEnvironment(t *testing.T) {
	collections, err := ReadYaak([]byte(`{"yaakSchema": 4, "resources": {"workspaces": [{"id": "w", "name": "A"}],
		"environments": [{"workspaceId": "w", "name": "Global Variables", "parentModel": "workspace",
			"variables": [{"name": "key", "value": "${[ secure(value='YENC_x') ]}"}, {"name": "loop", "value": "${[ loop ]}"}]}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	environments := collections[0].Environments
	if len(environments) != 1 || !slices.Equal(environments[0].SecretVariables, []string{"key"}) {
		t.Errorf("unexpected environments: %+v", environments)
	}
	if collections[0].Variables["loop"] != "{{loop}}" {
		t.Errorf("a variable using itself must be kept, got %v", collections[0].Variables)
	}
}

func TestYaakRoundTrip(t *testing.T) {
	inherit := &domain.Authentication{Type: domain.AuthenticationInherit}
	none := &domain.Body{Type: domain.BodyNone}
	request := func(name string, change func(*domain.Request)) Request {
		result := domain.Request{Name: name, Method: "GET", Protocol: domain.ProtocolHTTP, URL: "https://a.test", Authentication: inherit, Body: none}
		change(&result)
		return Request{Name: name, Request: result}
	}
	header := domain.Header{Name: "Content-Type", Value: "application/vnd.api+json", Enabled: true}
	original := Collection{
		Name:           "Shop",
		Documentation:  "Docs",
		Variables:      map[string]string{"host": "a.test"},
		Headers:        []domain.Header{{Name: "X-Off", Value: "1"}},
		Authentication: &domain.Authentication{Type: domain.AuthenticationAPIKey, Key: "k", Value: "{{key}}", Location: "query"},
		Environments:   []Environment{{Name: "Dev", Variables: map[string]string{"host": "b.test"}}},
		Folders: []Folder{{
			Name:           "Users",
			Documentation:  "About users",
			Variables:      map[string]string{"page": "1"},
			Authentication: &domain.Authentication{Type: domain.AuthenticationNone},
			Requests: []Request{
				request("JSON", func(r *domain.Request) {
					r.Method = "POST"
					r.Headers = []domain.Header{header}
					r.Body = &domain.Body{Type: domain.BodyJSON, Content: `{"id": "{{$uuid}}", "n": {{$randomInt}}, "d": "{{$date}}", "t": "<{{host}}>"}`}
				}),
				request("Path", func(r *domain.Request) {
					r.URL = "https://{{host}}/users/:id"
					r.PathParameters = []domain.PathParameter{{Name: "id", Value: "{{page}}"}}
					r.Parameters = []domain.Parameter{{Name: "q", Value: "é", Enabled: true}, {Name: "off", Value: "1"}}
				}),
			},
			Folders: []Folder{},
		}},
		Requests: []Request{
			request("OAuth", func(r *domain.Request) {
				r.Authentication = &domain.Authentication{Type: domain.AuthenticationOAuth2, GrantType: domain.OAuth2GrantClientCredentials,
					ClientID: "id", ClientSecret: "{{secret}}", TokenURL: "https://a.test/token", Scopes: []string{"read", "write"}, Audience: "api"}
			}),
			request("Socket", func(r *domain.Request) { r.Protocol = domain.ProtocolWebSocket; r.URL = "wss://a.test" }),
		},
	}

	content, warnings, err := WriteYaak([]Collection{original})
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	if len(warnings) != 0 {
		t.Errorf("unexpected warnings: %v", warnings)
	}
	collections, err := ReadYaak(content)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	actual := collections[0]
	if len(actual.Warnings) != 0 {
		t.Errorf("unexpected warnings: %v", actual.Warnings)
	}
	actualJSON, _ := json.MarshalIndent(actual, "", " ")
	original.Warnings = actual.Warnings
	originalJSON, _ := json.MarshalIndent(original, "", " ")
	if string(actualJSON) != string(originalJSON) {
		t.Errorf("the collection changed:\n%s\nexpected:\n%s", actualJSON, originalJSON)
	}
}

func TestWriteYaakTellsWhatIsLost(t *testing.T) {
	content, warnings, err := WriteYaak([]Collection{{
		Name:         "Shop",
		Environments: []Environment{{Name: "Dev", Variables: map[string]string{"token": "leak"}, SecretVariables: []string{"token"}}},
		Requests: []Request{{Name: "List", Request: domain.Request{
			Name: "List", Method: "POST", URL: "https://a.test/list?from=:from&x=1#top",
			PathParameters: []domain.PathParameter{{Name: "from", Value: "2026"}},
			Body:           &domain.Body{Type: domain.BodyText, Content: "{{$randomHex}}"},
			Scripts:        &domain.Scripts{PreRequest: "awake.log(1)"},
			Authentication: &domain.Authentication{Type: "plugin:hmac/sign"},
		}}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(content), "leak") {
		t.Error("a secret was exported")
	}
	var document yaakDocument
	if err := json.Unmarshal(content, &document); err != nil {
		t.Fatal(err)
	}
	request := document.Resources.HTTPRequests[0]
	// Yaak has no placeholder in the query.
	if request.URL != "https://a.test/list?x=1#top" || request.URLParameters[0].Name != "from" || request.URLParameters[0].Value != "2026" {
		t.Errorf("unexpected address: %s %+v", request.URL, request.URLParameters)
	}
	if *request.AuthenticationType != "none" || request.Headers[0].Value != "text/plain" {
		t.Errorf("unexpected request: %+v", request)
	}
	joined := strings.Join(warnings, "\n")
	for _, expected := range []string{"secret values", "scripts", "plugin", "$randomHex"} {
		if !strings.Contains(joined, expected) {
			t.Errorf("expected a warning about %q in:\n%s", expected, joined)
		}
	}
}

func TestServiceImportsAndExportsYaak(t *testing.T) {
	sourcePath := filepath.Join(t.TempDir(), "yaak.json")
	if err := os.WriteFile(sourcePath, []byte(yaakExport), 0o600); err != nil {
		t.Fatal(err)
	}
	writer := newFakeWriter()
	// The format is detected, as on the first launch.
	result, err := NewService(writer, fakeSource{}).Import(t.TempDir(), sourcePath, "")
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if result.Requests != 5 || result.Environments != 1 || writer.folders["collections/shop/orders-co"].Name != "Orders & co" {
		t.Errorf("unexpected import: %+v %+v", result, writer.folders)
	}

	service := NewService(newFakeWriter(), fakeSource{collections: []CollectionSnapshot{
		{Name: "One", Requests: []RequestSnapshot{{RelativePath: "users/a.yaml", Request: domain.Request{Name: "A", Method: "GET", URL: "https://a.test"}}},
			Folders: map[string]domain.Collection{"users": {Name: "The users"}}},
		{Name: "Two"},
	}})
	single, err := service.Export("", filepath.Join(t.TempDir(), "all"), FormatYaak, ExportOptions{})
	if err != nil || len(single.Paths) != 1 || !strings.HasSuffix(single.Paths[0], "all.json") {
		t.Fatalf("unexpected export: %+v, %v", single, err)
	}
	content, _ := os.ReadFile(single.Paths[0])
	if !strings.Contains(string(content), `"The users"`) || strings.Count(string(content), `"model": "workspace"`) != 2 {
		t.Errorf("unexpected document:\n%s", content)
	}
	split, err := service.Export("", t.TempDir(), FormatYaak, ExportOptions{SplitCollections: true})
	if err != nil || len(split.Paths) != 2 || !strings.HasSuffix(split.Paths[0], "one.yaak.json") {
		t.Errorf("unexpected split export: %+v, %v", split, err)
	}
}
