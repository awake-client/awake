package interop

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func newPostmanServer(t *testing.T) *httptest.Server {
	t.Helper()
	responses := map[string]string{
		"/collections": `{"collections": [
			{"uid": "2-b", "name": "billing"},
			{"uid": "1-a", "name": "Accounts"}
		]}`,
		"/collections/1-a": `{"collection": {
			"info": {"name": "Accounts", "schema": "https://schema.getpostman.com/json/collection/v2.1.0/collection.json"},
			"item": [{"name": "List accounts", "request": {"method": "GET", "url": "{{baseUrl}}/accounts"}}]
		}}`,
		"/environments": `{"environments": [{"uid": "9-e"}]}`,
		"/environments/9-e": `{"environment": {"name": "Staging", "values": [
			{"key": "baseUrl", "value": "https://staging.example.com", "enabled": true},
			{"key": "token", "value": "s3cret", "type": "secret", "enabled": true},
			{"key": "retries", "value": 3},
			{"key": "off", "value": "x", "enabled": false}
		]}}`,
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("X-Api-Key") != "valid" {
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		body, ok := responses[request.URL.Path]
		if !ok {
			writer.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = writer.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return server
}

func newPostmanService(t *testing.T, writer *fakeWriter) *Service {
	server := newPostmanServer(t)
	service := NewService(writer, fakeSource{})
	service.postman = postmanAPI{baseURL: server.URL, client: server.Client()}
	return service
}

func TestListPostmanCollectionsSortsByName(t *testing.T) {
	service := newPostmanService(t, newFakeWriter())

	collections, err := service.ListPostmanCollections(" valid ")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(collections) != 2 || collections[0].Name != "Accounts" || collections[1].ID != "2-b" {
		t.Fatalf("unexpected collections: %+v", collections)
	}
}

func TestListPostmanCollectionsReportsARefusedKey(t *testing.T) {
	service := newPostmanService(t, newFakeWriter())

	if _, err := service.ListPostmanCollections("wrong"); !errors.Is(err, ErrPostmanAPIKey) {
		t.Fatalf("expected ErrPostmanAPIKey, got %v", err)
	}
	if _, err := service.ListPostmanCollections(""); !errors.Is(err, ErrPostmanAPIKey) {
		t.Fatalf("expected ErrPostmanAPIKey for an empty key, got %v", err)
	}
}

func TestImportFromPostmanWritesCollectionsAndWorkspaceEnvironments(t *testing.T) {
	writer := newFakeWriter()
	service := newPostmanService(t, writer)

	result, err := service.ImportFromPostman(t.TempDir(), "valid", []string{"1-a"}, true)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if result.Collections != 1 || result.Requests != 1 || result.Environments != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}

	environment, ok := writer.environments["/environments/staging"]
	if !ok {
		t.Fatalf("expected a workspace environment, got %v", writer.environments)
	}
	if environment.Variables["baseUrl"] != "https://staging.example.com" || environment.Variables["retries"] != "3" {
		t.Errorf("unexpected variables: %v", environment.Variables)
	}
	if _, kept := environment.Variables["off"]; kept {
		t.Error("a disabled variable was imported")
	}
	if _, leaked := environment.Variables["token"]; leaked || len(environment.SecretVariables) != 1 {
		t.Errorf("the secret value must stay out of the files: %+v", environment)
	}
}

func TestImportFromPostmanNeedsACollection(t *testing.T) {
	service := newPostmanService(t, newFakeWriter())

	if _, err := service.ImportFromPostman(t.TempDir(), "valid", nil, false); !errors.Is(err, ErrNoPostmanCollection) {
		t.Fatalf("expected ErrNoPostmanCollection, got %v", err)
	}
}
