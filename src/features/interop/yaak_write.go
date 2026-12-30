package interop

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/awake-client/awake/src/domain"
)

// WriteYaak renders collections as a Yaak export, one workspace each. It also
// returns what the document could not hold.
func WriteYaak(collections []Collection) ([]byte, []string, error) {
	writer := yaakWriter{resources: yaakResources{
		Workspaces:        []yaakWorkspace{},
		Environments:      []yaakEnvironment{},
		Folders:           []yaakFolder{},
		HTTPRequests:      []yaakRequest{},
		GRPCRequests:      []yaakRequest{},
		WebSocketRequests: []yaakRequest{},
	}}
	for _, collection := range collections {
		writer.collection(collection)
	}

	schema := yaakSchema
	content, err := marshalReadable(yaakDocument{
		YaakVersion: "awake",
		YaakSchema:  &schema,
		Timestamp:   time.Now().UTC().Format("2006-01-02T15:04:05"),
		Resources:   writer.resources,
	})
	if err != nil {
		return nil, nil, err
	}
	return []byte(content + "\n"), writer.warnings, nil
}

type yaakWriter struct {
	resources  yaakResources
	warnings   []string
	identifier int
}

func (writer *yaakWriter) warn(format string, arguments ...any) {
	warning := fmt.Sprintf(format, arguments...)
	if !slices.Contains(writer.warnings, warning) {
		writer.warnings = append(writer.warnings, warning)
	}
}

// nextID returns a placeholder Yaak replaces with an identifier of its own,
// so importing an export twice never overwrites anything.
func (writer *yaakWriter) nextID(model string) string {
	writer.identifier++
	return fmt.Sprintf("GENERATE_ID::%s_%d", model, writer.identifier)
}

func (writer *yaakWriter) text(value string, location string) string {
	converted, unsupported := toYaakTemplate(value)
	for _, placeholder := range unsupported {
		writer.warn("%s: %s has no counterpart in Yaak and was kept as text", location, placeholder)
	}
	return converted
}

func (writer *yaakWriter) collection(collection Collection) {
	workspaceID := writer.nextID("workspace")
	writer.resources.Workspaces = append(writer.resources.Workspaces, yaakWorkspace{
		Model:        "workspace",
		ID:           workspaceID,
		Name:         collection.Name,
		Description:  collection.Documentation,
		yaakSettings: writer.settings(collection.Headers, collection.Authentication, collection.Name),
	})

	writer.environment(yaakEnvironment{
		WorkspaceID: workspaceID,
		Name:        "Global Variables",
		ParentModel: "workspace",
	}, collection.Variables, nil)
	for _, environment := range collection.Environments {
		writer.environment(yaakEnvironment{
			WorkspaceID: workspaceID,
			Name:        environment.Name,
			ParentModel: "environment",
		}, environment.Variables, environment.SecretVariables)
		if len(environment.SecretVariables) > 0 {
			writer.warn("%s, environment %s: secret values are not exported, fill them in Yaak: %s",
				collection.Name, environment.Name, strings.Join(environment.SecretVariables, ", "))
		}
	}

	writer.entries(workspaceID, nil, collection.Requests, collection.Folders, collection.Name)
}

func (writer *yaakWriter) environment(environment yaakEnvironment, variables map[string]string, secrets []string) {
	environment.Model = "environment"
	environment.ID = writer.nextID("environment")
	environment.Public = true
	environment.Variables = []yaakPair{}
	for _, name := range slices.Sorted(maps.Keys(variables)) {
		if !slices.Contains(secrets, name) {
			environment.Variables = append(environment.Variables,
				newYaakPair(name, writer.text(variables[name], "environment "+environment.Name), true))
		}
	}
	for _, name := range secrets {
		environment.Variables = append(environment.Variables, newYaakPair(name, "", true))
	}
	writer.resources.Environments = append(writer.resources.Environments, environment)
}

func (writer *yaakWriter) entries(workspaceID string, folderID *string, requests []Request, folders []Folder, location string) {
	position := 0.0
	for _, folder := range folders {
		identifier := writer.nextID("folder")
		path := location + "/" + folder.Name
		writer.resources.Folders = append(writer.resources.Folders, yaakFolder{
			Model:        "folder",
			ID:           identifier,
			WorkspaceID:  workspaceID,
			FolderID:     folderID,
			Name:         folder.Name,
			Description:  folder.Documentation,
			SortPriority: position,
			yaakSettings: writer.settings(folder.Headers, folder.Authentication, path),
		})
		position++
		if len(folder.Variables) > 0 {
			writer.environment(yaakEnvironment{
				WorkspaceID: workspaceID,
				Name:        "Folder Environment",
				ParentModel: "folder",
				ParentID:    &identifier,
			}, folder.Variables, nil)
		}
		writer.entries(workspaceID, &identifier, folder.Requests, folder.Folders, path)
	}
	for _, request := range requests {
		writer.request(workspaceID, folderID, request, position, location+"/"+request.Name)
		position++
	}
}

func (writer *yaakWriter) request(workspaceID string, folderID *string, source Request, position float64, location string) {
	request := source.Request
	address, parameters := writer.address(request, location)
	converted := yaakRequest{
		WorkspaceID:   workspaceID,
		FolderID:      folderID,
		Name:          source.Name,
		Description:   request.Documentation,
		SortPriority:  position,
		URL:           address,
		URLParameters: parameters,
		yaakSettings:  writer.settings(request.Headers, request.Authentication, location),
	}
	if request.Scripts != nil && (strings.TrimSpace(request.Scripts.PreRequest) != "" || strings.TrimSpace(request.Scripts.PostResponse) != "") {
		writer.warn("%s: scripts are not exported, Yaak does not support them", location)
	}

	if request.Protocol == domain.ProtocolWebSocket {
		converted.Model = "websocket_request"
		converted.ID = writer.nextID("websocket_request")
		writer.resources.WebSocketRequests = append(writer.resources.WebSocketRequests, converted)
		return
	}

	converted.Model = "http_request"
	converted.ID = writer.nextID("http_request")
	converted.Method = request.Method
	writer.body(request.Body, &converted, location)
	writer.resources.HTTPRequests = append(writer.resources.HTTPRequests, converted)
}

// address converts the URL and its parameters. Yaak fills :name segments from
// the parameters, but only in the path, so a query placeholder becomes a
// query parameter.
func (writer *yaakWriter) address(request domain.Request, location string) (string, []yaakPair) {
	values := map[string]string{}
	for _, parameter := range request.PathParameters {
		values[parameter.Name] = parameter.Value
	}

	parameters := []yaakPair{}
	added := map[string]bool{}
	for _, placeholder := range domain.URLPlaceholders(request.URL) {
		if !placeholder.InQuery && !added[placeholder.Name] {
			added[placeholder.Name] = true
			parameters = append(parameters, newYaakPair(":"+placeholder.Name, writer.text(values[placeholder.Name], location), true))
		}
	}

	address, fragment, hasFragment := strings.Cut(request.URL, "#")
	path, query, hasQuery := strings.Cut(address, "?")
	if hasQuery {
		kept := []string{}
		for _, pair := range strings.Split(query, "&") {
			name, value, _ := strings.Cut(pair, "=")
			placeholders := domain.URLPlaceholders("?=" + value)
			if len(placeholders) == 1 {
				parameters = append(parameters, newYaakPair(writer.text(name, location), writer.text(values[placeholders[0].Name], location), true))
			} else {
				kept = append(kept, pair)
			}
		}
		address = path
		if len(kept) > 0 {
			address += "?" + strings.Join(kept, "&")
		}
	}
	if hasFragment {
		address += "#" + fragment
	}

	for _, parameter := range request.Parameters {
		if parameter.Name != "" {
			parameters = append(parameters, newYaakPair(writer.text(parameter.Name, location), writer.text(parameter.Value, location), parameter.Enabled))
		}
	}
	return writer.text(address, location), parameters
}

// body converts the body. Yaak sends no content type of its own, so the one
// Awake adds becomes a header.
func (writer *yaakWriter) body(body *domain.Body, converted *yaakRequest, location string) {
	if body == nil || body.Type == domain.BodyNone {
		return
	}
	normalized := *body
	normalized.NormalizeForm()

	kind, contentType := "other", "text/plain"
	content := map[string]any{}
	switch normalized.Type {
	case domain.BodyJSON:
		kind, contentType = "application/json", "application/json"
	case domain.BodyXML:
		kind, contentType = "text/xml", "application/xml"
	case domain.BodyFormURLEncoded:
		kind, contentType = "application/x-www-form-urlencoded", "application/x-www-form-urlencoded"
	case domain.BodyMultipart:
		kind, contentType = "multipart/form-data", "multipart/form-data"
	case domain.BodyBinary:
		kind, contentType = "binary", ""
	}

	switch {
	case normalized.IsForm():
		fields := []yaakPair{}
		for _, field := range normalized.Fields {
			fields = append(fields, newYaakPair(writer.text(field.Name, location), writer.text(field.Value, location), field.Enabled))
		}
		content["form"] = fields
	case normalized.Type == domain.BodyBinary:
		content["filePath"] = writer.text(normalized.Content, location)
	default:
		content["text"] = writer.text(normalized.Content, location)
	}
	converted.BodyType, converted.Body = &kind, content

	hasContentType := slices.ContainsFunc(converted.Headers, func(header yaakPair) bool {
		return header.isEnabled() && strings.EqualFold(header.Name, "Content-Type")
	})
	if contentType != "" && !hasContentType {
		converted.Headers = append(converted.Headers, newYaakPair("Content-Type", contentType, true))
	}
}

func (writer *yaakWriter) settings(headers []domain.Header, authentication *domain.Authentication, location string) yaakSettings {
	settings := yaakSettings{Authentication: map[string]any{}, Headers: []yaakPair{}}
	for _, header := range headers {
		if header.Name != "" {
			settings.Headers = append(settings.Headers, newYaakPair(writer.text(header.Name, location), writer.text(header.Value, location), header.Enabled))
		}
	}
	if authentication == nil || authentication.Type == domain.AuthenticationInherit {
		return settings
	}

	kind := "none"
	set := func(name string, value string) {
		settings.Authentication[name] = writer.text(value, location)
	}
	switch authentication.Type {
	case domain.AuthenticationNone:
	case domain.AuthenticationBasic:
		kind = "basic"
		set("username", authentication.Username)
		set("password", authentication.Password)
	case domain.AuthenticationBearer:
		kind = "bearer"
		set("token", authentication.Token)
	case domain.AuthenticationAPIKey:
		kind = "apikey"
		placement := "header"
		if authentication.Location == "query" {
			placement = "query"
		}
		set("location", placement)
		set("key", authentication.Key)
		set("value", authentication.Value)
	case domain.AuthenticationOAuth2:
		kind = writer.oauth2(*authentication, set, settings.Authentication)
	default:
		writer.warn("%s: %s authentication comes from a plugin and was not exported", location, authentication.Type)
	}
	settings.AuthenticationType = &kind
	return settings
}

func (writer *yaakWriter) oauth2(authentication domain.Authentication, set func(string, string), fields map[string]any) string {
	// A bare access token is sent as it is, without any flow.
	if authentication.GrantType == "" && authentication.Token != "" {
		set("token", authentication.Token)
		return "bearer"
	}

	grantType := "authorization_code"
	switch authentication.GrantType {
	case domain.OAuth2GrantClientCredentials:
		grantType = "client_credentials"
	case domain.OAuth2GrantPassword:
		grantType = "password"
		set("username", authentication.Username)
		set("password", authentication.Password)
	default:
		set("authorizationUrl", authentication.AuthorizationURL)
		set("redirectUri", authentication.RedirectURL)
		// Awake always proves the exchange with PKCE.
		fields["usePkce"] = true
	}
	set("grantType", grantType)
	set("clientId", authentication.ClientID)
	set("clientSecret", authentication.ClientSecret)
	set("accessTokenUrl", authentication.TokenURL)
	set("scope", strings.Join(authentication.Scopes, " "))
	set("audience", authentication.Audience)
	// Left out, Yaak would send them in the Authorization header.
	fields["credentials"] = "body"
	return "oauth2"
}

func newYaakPair(name string, value string, enabled bool) yaakPair {
	return yaakPair{Enabled: &enabled, Name: name, Value: value}
}
