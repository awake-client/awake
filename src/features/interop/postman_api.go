package interop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

const (
	postmanAPIBaseURL = "https://api.getpostman.com"
	postmanAPITimeout = 30 * time.Second
	// postmanResponseLimit bounds one response of the Postman API.
	postmanResponseLimit = 64 << 20
)

var (
	// ErrPostmanAPIKey is returned when the Postman API refuses the key.
	ErrPostmanAPIKey = errors.New("interop: Postman refused the API key")
	// ErrNoPostmanCollection is returned when no collection was chosen.
	ErrNoPostmanCollection = errors.New("interop: choose at least one Postman collection")
)

// PostmanCloudCollection is a collection of a Postman account.
type PostmanCloudCollection struct {
	ID   string
	Name string
}

// postmanAPI reaches the Postman API. Tests point it to a local server.
type postmanAPI struct {
	baseURL string
	client  *http.Client
}

func defaultPostmanAPI() postmanAPI {
	return postmanAPI{baseURL: postmanAPIBaseURL, client: &http.Client{Timeout: postmanAPITimeout}}
}

// ListPostmanCollections lists the collections an API key gives access to.
// The key is only used for this call: Awake does not keep it.
func (service *Service) ListPostmanCollections(apiKey string) ([]PostmanCloudCollection, error) {
	var listing struct {
		Collections []struct {
			UID  string `json:"uid"`
			Name string `json:"name"`
		} `json:"collections"`
	}
	if err := service.postman.get(apiKey, "/collections", &listing); err != nil {
		return nil, err
	}

	collections := make([]PostmanCloudCollection, 0, len(listing.Collections))
	for _, collection := range listing.Collections {
		if collection.UID != "" {
			collections = append(collections, PostmanCloudCollection{ID: collection.UID, Name: collection.Name})
		}
	}
	sort.SliceStable(collections, func(left, right int) bool {
		return strings.ToLower(collections[left].Name) < strings.ToLower(collections[right].Name)
	})
	return collections, nil
}

// ImportFromPostman downloads collections of a Postman account and writes
// them into a workspace. With withEnvironments, the environments of the
// account become environments of the workspace, as they are in Postman:
// secret values stay out of the files.
func (service *Service) ImportFromPostman(workspaceRoot string, apiKey string, collectionIDs []string, withEnvironments bool) (ImportResult, error) {
	if len(collectionIDs) == 0 {
		return ImportResult{}, ErrNoPostmanCollection
	}

	collections := make([]Collection, 0, len(collectionIDs))
	for _, identifier := range collectionIDs {
		var document struct {
			Collection json.RawMessage `json:"collection"`
		}
		if err := service.postman.get(apiKey, "/collections/"+url.PathEscape(identifier), &document); err != nil {
			return ImportResult{}, err
		}
		read, err := ReadPostman(document.Collection)
		if errors.Is(err, ErrEmptyCollection) {
			// An empty collection is skipped rather than failing the others.
			continue
		}
		if err != nil {
			return ImportResult{}, err
		}
		collections = append(collections, read...)
	}

	result, err := service.writeCollections(workspaceRoot, collections)
	if err != nil || !withEnvironments {
		return result, err
	}

	environments, err := service.postmanEnvironments(apiKey)
	if err != nil {
		return result, err
	}
	written, warnings, err := service.writeEnvironments(workspaceRoot, "", environments)
	result.Environments += written
	result.Warnings = append(result.Warnings, warnings...)
	return result, err
}

func (service *Service) postmanEnvironments(apiKey string) ([]Environment, error) {
	var listing struct {
		Environments []struct {
			UID string `json:"uid"`
		} `json:"environments"`
	}
	if err := service.postman.get(apiKey, "/environments", &listing); err != nil {
		return nil, err
	}

	environments := make([]Environment, 0, len(listing.Environments))
	for _, summary := range listing.Environments {
		var document struct {
			Environment struct {
				Name   string `json:"name"`
				Values []struct {
					Key     string `json:"key"`
					Value   any    `json:"value"`
					Enabled *bool  `json:"enabled"`
					Type    string `json:"type"`
				} `json:"values"`
			} `json:"environment"`
		}
		if err := service.postman.get(apiKey, "/environments/"+url.PathEscape(summary.UID), &document); err != nil {
			return nil, err
		}

		environment := Environment{Name: document.Environment.Name, Variables: map[string]string{}}
		for _, value := range document.Environment.Values {
			if value.Key == "" || (value.Enabled != nil && !*value.Enabled) {
				continue
			}
			if value.Type == "secret" {
				environment.SecretVariables = append(environment.SecretVariables, value.Key)
				continue
			}
			environment.Variables[value.Key] = postmanValueString(value.Value)
		}
		environments = append(environments, environment)
	}
	return environments, nil
}

// postmanValueString renders a variable value, which Postman may store as a
// number or a boolean.
func postmanValueString(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	default:
		encoded, err := json.Marshal(typed)
		if err != nil {
			return fmt.Sprint(typed)
		}
		return string(encoded)
	}
}

func (api postmanAPI) get(apiKey string, path string, target any) error {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return ErrPostmanAPIKey
	}

	requestContext, cancel := context.WithTimeout(context.Background(), postmanAPITimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(requestContext, http.MethodGet, api.baseURL+path, nil)
	if err != nil {
		return fmt.Errorf("postman: %w", err)
	}
	request.Header.Set("X-Api-Key", apiKey)
	request.Header.Set("Accept", "application/json")

	response, err := api.client.Do(request)
	if err != nil {
		return fmt.Errorf("postman: reach the Postman API: %w", err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, postmanResponseLimit))
	if err != nil {
		return fmt.Errorf("postman: read the response: %w", err)
	}
	switch {
	case response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden:
		return ErrPostmanAPIKey
	case response.StatusCode < 200 || response.StatusCode > 299:
		return fmt.Errorf("postman: the Postman API answered %s", response.Status)
	}
	if err := json.Unmarshal(body, target); err != nil {
		return fmt.Errorf("postman: decode the response: %w", err)
	}
	return nil
}
