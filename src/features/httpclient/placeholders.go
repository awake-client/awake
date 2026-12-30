package httpclient

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/awake-client/awake/src/domain"
	"github.com/awake-client/awake/src/shared/variables"
)

var (
	// credentialName matches the headers, parameters and form fields that
	// usually carry a credential.
	credentialName = regexp.MustCompile(`(?i)token|secret|password|passwd|api[-_.]?key|access[-_.]?key|authorization|cookie|credential|signature`)

	wordBoundary      = regexp.MustCompile(`([a-z0-9])([A-Z])`)
	placeholderSpacer = regexp.MustCompile(`[^A-Za-z0-9]+`)
)

// buildRequestWithoutCredentials builds a request that can be shared. Secrets
// are not read, no OAuth 2 token is obtained and no plugin runs: placeholders
// stand for the secret variables, the authentication, the values plugins
// compute, and what is named like a credential. A credential written in
// clear in a body that is not a form is not recognized.
func (service *Service) buildRequestWithoutCredentials(request domain.Request, labeledLayers []variables.Layer) (*http.Request, error) {
	placeholders := map[string]string{}
	for _, name := range variables.EffectiveSecretNames(labeledLayers) {
		// These two choose the authentication, and are not credentials.
		if name != domain.AuthTypeVariable && name != domain.GrantTypeVariable {
			placeholders[name] = placeholderFor(name)
		}
	}
	layers := append(variables.Maps(labeledLayers), placeholders)
	if err := applyEnvironmentAuthentication(&request, layers); err != nil {
		return nil, err
	}

	authentication := authenticationPlaceholder(resolvedAuthentication(request.Authentication))
	request.Authentication = &authentication
	request.PathParameters = slices.Clone(request.PathParameters)
	for index, parameter := range request.PathParameters {
		if credentialName.MatchString(parameter.Name) {
			request.PathParameters[index].Value = placeholderFor(parameter.Name)
		}
	}
	if request.Body != nil {
		body := *request.Body
		body.NormalizeForm()
		body.Fields = slices.Clone(body.Fields)
		for index, field := range body.Fields {
			if credentialName.MatchString(field.Name) {
				body.Fields[index].Value = placeholderFor(field.Name)
			}
		}
		request.Body = &body
	}

	if service.plugins != nil {
		encoded, err := json.Marshal(request)
		if err != nil {
			return nil, fmt.Errorf("read the placeholders of the request: %w", err)
		}
		for _, name := range variables.ExternalDynamicNames(string(encoded)) {
			placeholders[name] = placeholderFor(name)
		}
	}

	httpRequest, err := buildHTTPRequestWithContext(context.Background(), request, layers, "")
	if err != nil {
		return nil, err
	}
	hideCredentials(httpRequest)
	return httpRequest, nil
}

// authenticationPlaceholder keeps the kind of authentication, without its
// values. What a plugin adds to sign a request is unknown, and left out.
func authenticationPlaceholder(authentication domain.Authentication) domain.Authentication {
	switch authentication.Type {
	case domain.AuthenticationBasic:
		return domain.Authentication{Type: domain.AuthenticationBasic}
	case domain.AuthenticationBearer, domain.AuthenticationOAuth2:
		return domain.Authentication{Type: domain.AuthenticationBearer, Token: "YOUR_TOKEN"}
	case domain.AuthenticationAPIKey:
		authentication.Value = "YOUR_API_KEY"
		return authentication
	default:
		return domain.Authentication{Type: domain.AuthenticationNone}
	}
}

// hideCredentials replaces the credentials found by their place or name in the
// URL and headers.
func hideCredentials(httpRequest *http.Request) {
	if httpRequest.URL.User != nil {
		httpRequest.URL.User = url.User("YOUR_CREDENTIALS")
	}
	query := httpRequest.URL.Query()
	for name := range query {
		if credentialName.MatchString(name) {
			query.Set(name, placeholderFor(name))
		}
	}
	httpRequest.URL.RawQuery = query.Encode()

	for name, values := range httpRequest.Header {
		if !credentialName.MatchString(name) {
			continue
		}
		placeholder := placeholderFor(name)
		if strings.HasSuffix(strings.ToLower(name), "authorization") {
			placeholder = "YOUR_CREDENTIALS"
			if scheme, _, found := strings.Cut(values[0], " "); found {
				if strings.EqualFold(scheme, "bearer") {
					placeholder = "YOUR_TOKEN"
				}
				placeholder = scheme + " " + placeholder
			}
		}
		httpRequest.Header[name] = []string{placeholder}
	}
}

// placeholderFor names a missing value: apiToken becomes YOUR_API_TOKEN. It
// needs no escaping in a URL, a shell or a script.
func placeholderFor(name string) string {
	words := wordBoundary.ReplaceAllString(name, "${1}_${2}")
	words = strings.Trim(placeholderSpacer.ReplaceAllString(words, "_"), "_")
	return "YOUR_" + strings.ToUpper(words)
}
