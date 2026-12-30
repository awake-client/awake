package interop

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"sort"
	"strings"

	"github.com/awake-client/awake/src/domain"
)

// yaakSchema is the version of the documents Yaak writes.
const yaakSchema = 4

// yaakDocument is a Yaak export. It holds flat lists of models that refer to
// each other by identifier, for one or several workspaces.
type yaakDocument struct {
	YaakVersion string        `json:"yaakVersion"`
	YaakSchema  *int          `json:"yaakSchema"`
	Timestamp   string        `json:"timestamp"`
	Resources   yaakResources `json:"resources"`
}

type yaakResources struct {
	Workspaces        []yaakWorkspace   `json:"workspaces"`
	Environments      []yaakEnvironment `json:"environments"`
	Folders           []yaakFolder      `json:"folders"`
	HTTPRequests      []yaakRequest     `json:"httpRequests"`
	GRPCRequests      []yaakRequest     `json:"grpcRequests"`
	WebSocketRequests []yaakRequest     `json:"websocketRequests"`
	// Requests is the name HTTP requests had in the first schema.
	Requests []yaakRequest `json:"requests,omitempty"`
}

// yaakSettings are the fields a workspace, a folder and a request share. A
// null authentication type inherits.
type yaakSettings struct {
	Authentication     map[string]any `json:"authentication"`
	AuthenticationType *string        `json:"authenticationType"`
	Headers            []yaakPair     `json:"headers"`
}

type yaakWorkspace struct {
	Model       string `json:"model"`
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	yaakSettings
	// Variables belonged to the workspace until the second schema.
	Variables []yaakPair `json:"variables,omitempty"`
}

type yaakEnvironment struct {
	Model       string     `json:"model"`
	ID          string     `json:"id"`
	WorkspaceID string     `json:"workspaceId"`
	Name        string     `json:"name"`
	Public      bool       `json:"public"`
	ParentModel string     `json:"parentModel"`
	ParentID    *string    `json:"parentId"`
	Variables   []yaakPair `json:"variables"`
	// Base and EnvironmentID told the base environment in earlier schemas.
	Base          bool            `json:"base,omitempty"`
	EnvironmentID json.RawMessage `json:"environmentId,omitempty"`
}

type yaakFolder struct {
	Model        string  `json:"model"`
	ID           string  `json:"id"`
	WorkspaceID  string  `json:"workspaceId"`
	FolderID     *string `json:"folderId"`
	Name         string  `json:"name"`
	Description  string  `json:"description"`
	SortPriority float64 `json:"sortPriority"`
	yaakSettings
}

type yaakRequest struct {
	Model         string         `json:"model"`
	ID            string         `json:"id"`
	WorkspaceID   string         `json:"workspaceId"`
	FolderID      *string        `json:"folderId"`
	Name          string         `json:"name"`
	Description   string         `json:"description"`
	SortPriority  float64        `json:"sortPriority"`
	Method        string         `json:"method,omitempty"`
	URL           string         `json:"url"`
	URLParameters []yaakPair     `json:"urlParameters"`
	Body          map[string]any `json:"body,omitempty"`
	BodyType      *string        `json:"bodyType,omitempty"`
	// Message is the message a WebSocket request sends.
	Message string `json:"message,omitempty"`
	yaakSettings
}

// yaakPair is a variable, a header, a parameter or a form field. An absent
// enabled means true.
type yaakPair struct {
	Enabled *bool  `json:"enabled,omitempty"`
	Name    string `json:"name"`
	Value   string `json:"value"`
	File    string `json:"file,omitempty"`
}

func (pair yaakPair) isEnabled() bool {
	return pair.Enabled == nil || *pair.Enabled
}

// isBase reports whether an environment holds the variables of the whole
// workspace, in any schema.
func (environment yaakEnvironment) isBase() bool {
	if environment.ParentModel != "" {
		return environment.ParentModel == "workspace"
	}
	return environment.Base || string(environment.EnvironmentID) == "null"
}

// ReadYaak parses a Yaak export. Each workspace becomes a collection, and its
// environments the environments of that collection.
func ReadYaak(content []byte) ([]Collection, error) {
	var document yaakDocument
	if err := json.Unmarshal(content, &document); err != nil {
		return nil, fmt.Errorf("decode yaak export: %w", err)
	}
	if document.YaakSchema == nil {
		return nil, ErrUnsupportedFormat
	}
	document.Resources.HTTPRequests = append(document.Resources.HTTPRequests, document.Resources.Requests...)

	collections := make([]Collection, 0, len(document.Resources.Workspaces))
	for _, workspace := range document.Resources.Workspaces {
		reader := yaakReader{resources: document.Resources, workspace: workspace}
		collections = append(collections, reader.collection())
	}
	if len(collections) == 0 {
		return nil, ErrEmptyCollection
	}
	return collections, nil
}

// yaakReader converts one workspace of an export.
type yaakReader struct {
	resources yaakResources
	workspace yaakWorkspace
	warnings  []string
	// folderVariables are the variables of the folders, by identifier.
	folderVariables map[string]map[string]string
	visited         map[string]bool
}

func (reader *yaakReader) warn(format string, arguments ...any) {
	warning := fmt.Sprintf(format, arguments...)
	if !slices.Contains(reader.warnings, warning) {
		reader.warnings = append(reader.warnings, warning)
	}
}

// text converts the template tags of a value, and warns about those Awake
// has no counterpart for.
func (reader *yaakReader) text(value string, location string) string {
	converted, unsupported := fromYaakTemplate(value)
	for _, tag := range unsupported {
		reader.warn("%s: %s has no counterpart in Awake and was kept as text", location, tag)
	}
	return converted
}

func (reader *yaakReader) collection() Collection {
	name := strings.TrimSpace(reader.workspace.Name)
	if name == "" {
		name = "Imported collection"
	}
	collection := Collection{
		Name:           name,
		Documentation:  reader.workspace.Description,
		Headers:        reader.headers(reader.workspace.Headers, name),
		Authentication: reader.authentication(reader.workspace.yaakSettings, name),
	}
	reader.visited = map[string]bool{}
	collection.Variables, collection.Environments = reader.environments()
	collection.Requests, collection.Folders = reader.entries("", name)

	skipped := 0
	for _, request := range reader.resources.GRPCRequests {
		if request.WorkspaceID == reader.workspace.ID {
			skipped++
		}
	}
	if skipped > 0 {
		reader.warn("%s: %d gRPC requests skipped, Awake does not support gRPC", name, skipped)
	}
	collection.Warnings = reader.warnings
	return collection
}

// yaakScope holds converted variables. A secret keeps its name only, since
// Yaak encrypts the values.
type yaakScope struct {
	variables map[string]string
	secrets   []string
}

func (reader *yaakReader) scope(name string, pairs []yaakPair) yaakScope {
	scope := yaakScope{variables: map[string]string{}}
	for _, pair := range pairs {
		if pair.Name == "" || !pair.isEnabled() {
			continue
		}
		location := fmt.Sprintf("environment %s", name)
		variable := awakeVariableName(pair.Name)
		if variable != pair.Name {
			reader.warn("%s: variable %q renamed to %s", location, pair.Name, variable)
		}
		if _, exists := scope.variables[variable]; exists || slices.Contains(scope.secrets, variable) {
			reader.warn("%s: several variables are named %s, the last one was kept", location, variable)
			delete(scope.variables, variable)
			scope.secrets = slices.DeleteFunc(scope.secrets, func(secret string) bool { return secret == variable })
		}
		if isYaakSecret(pair.Value) {
			scope.secrets = append(scope.secrets, variable)
			continue
		}
		scope.variables[variable] = reader.text(pair.Value, location+", "+variable)
	}
	return scope
}

// environments converts the variables of the workspace and its environments.
// Yaak resolves variables inside the value of a variable, Awake does not, so
// these values are resolved here, for each environment.
func (reader *yaakReader) environments() (map[string]string, []Environment) {
	base := yaakScope{variables: map[string]string{}}
	baseName := "Global Variables"
	add := func(name string, pairs []yaakPair) {
		scope := reader.scope(name, pairs)
		maps.Copy(base.variables, scope.variables)
		base.secrets = append(base.secrets, scope.secrets...)
	}
	add(baseName, reader.workspace.Variables)

	var children []yaakEnvironment
	folders := map[string]yaakEnvironment{}
	for _, environment := range reader.resources.Environments {
		switch {
		case environment.WorkspaceID != reader.workspace.ID:
		case environment.ParentModel == "folder" && environment.ParentID != nil:
			folders[*environment.ParentID] = environment
		case environment.isBase():
			if environment.Name != "" {
				baseName = environment.Name
			}
			add(baseName, environment.Variables)
		default:
			children = append(children, environment)
		}
	}
	shared := resolveNested(base.variables, base.variables)

	reader.folderVariables = map[string]map[string]string{}
	for folderID, environment := range folders {
		scope := reader.scope(environment.Name, environment.Variables)
		if len(scope.secrets) > 0 {
			reader.warn("environment %s: folders cannot hold secrets in Awake, add them to an environment: %s", environment.Name, strings.Join(scope.secrets, ", "))
		}
		merged := maps.Clone(base.variables)
		maps.Copy(merged, scope.variables)
		resolved := resolveNested(scope.variables, merged)
		reader.warnUnresolved(environment.Name, resolved)
		reader.folderVariables[folderID] = resolved
	}

	// Without an environment, the secrets of the workspace need one: a
	// collection cannot hold secrets.
	if len(children) == 0 && len(base.secrets) > 0 {
		children = append(children, yaakEnvironment{Name: baseName})
	}

	environments := make([]Environment, 0, len(children))
	for _, child := range children {
		name := strings.TrimSpace(child.Name)
		if name == "" {
			name = "Environment"
		}
		scope := reader.scope(name, child.Variables)
		merged := maps.Clone(base.variables)
		for _, secret := range base.secrets {
			if _, overridden := scope.variables[secret]; !overridden && !slices.Contains(scope.secrets, secret) {
				scope.secrets = append(scope.secrets, secret)
			}
		}
		maps.Copy(merged, scope.variables)
		for _, secret := range scope.secrets {
			delete(merged, secret)
		}

		variables := resolveNested(scope.variables, merged)
		// A variable of the workspace may use one this environment changes.
		for variable, value := range resolveNested(base.variables, merged) {
			_, overridden := scope.variables[variable]
			if !overridden && !slices.Contains(scope.secrets, variable) && value != shared[variable] {
				variables[variable] = value
			}
		}
		reader.warnUnresolved(name, variables)
		environments = append(environments, Environment{Name: name, Variables: variables, SecretVariables: scope.secrets})
	}
	if len(environments) == 0 {
		reader.warnUnresolved(baseName, shared)
	}
	return shared, environments
}

func (reader *yaakReader) warnUnresolved(environment string, values map[string]string) {
	for _, name := range slices.Sorted(maps.Keys(values)) {
		if awakePlaceholder.MatchString(values[name]) {
			reader.warn("environment %s: %s uses another variable that could not be resolved: %s", environment, name, values[name])
		}
	}
}

// resolveNested replaces the references found in values, looking them up in
// scope. A reference to an unknown variable, or to itself, is kept.
func resolveNested(values map[string]string, scope map[string]string) map[string]string {
	var resolve func(value string, pending []string) string
	resolve = func(value string, pending []string) string {
		return awakePlaceholder.ReplaceAllStringFunc(value, func(placeholder string) string {
			name := awakePlaceholder.FindStringSubmatch(placeholder)[1]
			nested, found := scope[name]
			if !found || slices.Contains(pending, name) {
				return placeholder
			}
			return resolve(nested, append(slices.Clone(pending), name))
		})
	}

	resolved := make(map[string]string, len(values))
	for name, value := range values {
		resolved[name] = resolve(value, []string{name})
	}
	return resolved
}

// entries converts the requests and the folders of a folder, or those at the
// root of the workspace for an empty identifier, in the order Yaak shows.
func (reader *yaakReader) entries(folderID string, location string) ([]Request, []Folder) {
	inside := func(workspaceID string, parentID *string) bool {
		parent := ""
		if parentID != nil {
			parent = *parentID
		}
		return workspaceID == reader.workspace.ID && parent == folderID
	}

	var found []yaakRequest
	for _, request := range reader.resources.HTTPRequests {
		if inside(request.WorkspaceID, request.FolderID) {
			request.Model = "http_request"
			found = append(found, request)
		}
	}
	for _, request := range reader.resources.WebSocketRequests {
		if inside(request.WorkspaceID, request.FolderID) {
			request.Model = "websocket_request"
			found = append(found, request)
		}
	}
	sort.SliceStable(found, func(left, right int) bool { return found[left].SortPriority < found[right].SortPriority })

	requests := make([]Request, 0, len(found))
	for _, request := range found {
		if converted, ok := reader.request(request, location); ok {
			requests = append(requests, converted)
		}
	}

	var children []yaakFolder
	for _, folder := range reader.resources.Folders {
		// A damaged export could hold a folder inside itself.
		if inside(folder.WorkspaceID, folder.FolderID) && !reader.visited[folder.ID] {
			reader.visited[folder.ID] = true
			children = append(children, folder)
		}
	}
	sort.SliceStable(children, func(left, right int) bool { return children[left].SortPriority < children[right].SortPriority })

	folders := make([]Folder, 0, len(children))
	for _, folder := range children {
		name := strings.TrimSpace(folder.Name)
		if name == "" {
			name = "Folder"
		}
		path := location + "/" + name
		converted := Folder{
			Name:           name,
			Documentation:  folder.Description,
			Variables:      reader.folderVariables[folder.ID],
			Headers:        reader.headers(folder.Headers, path),
			Authentication: reader.authentication(folder.yaakSettings, path),
		}
		converted.Requests, converted.Folders = reader.entries(folder.ID, path)
		folders = append(folders, converted)
	}
	return requests, folders
}

func (reader *yaakReader) request(source yaakRequest, location string) (Request, bool) {
	name := strings.TrimSpace(source.Name)
	if name == "" {
		// Yaak shows the URL of a request without a name.
		name, _ = fromYaakTemplate(strings.TrimSpace(source.URL))
	}
	if name == "" {
		reader.warn("%s: skipped a request without a name and a URL", location)
		return Request{}, false
	}
	location += "/" + name

	converted := domain.Request{
		Name:           name,
		Method:         source.Method,
		Protocol:       domain.ProtocolHTTP,
		Headers:        reader.headers(source.Headers, location),
		Authentication: reader.authentication(source.yaakSettings, location),
		Documentation:  source.Description,
	}
	if strings.TrimSpace(converted.Method) == "" {
		converted.Method = domain.MethodGet
	}
	if converted.Authentication == nil {
		converted.Authentication = &domain.Authentication{Type: domain.AuthenticationInherit}
	}
	if source.Model == "websocket_request" {
		converted.Protocol = domain.ProtocolWebSocket
		converted.Method = domain.MethodGet
		if strings.TrimSpace(source.Message) != "" {
			reader.warn("%s: the message was not imported, Awake does not keep the messages of a WebSocket request", location)
		}
	}

	reader.address(source, &converted, location)
	reader.body(source, &converted, location)

	converted.ApplyDefaults()
	if err := converted.Validate(); err != nil {
		reader.warn("%s: skipped, its URL or its method %q is not supported", location, converted.Method)
		return Request{}, false
	}
	return Request{Name: name, Request: converted}, true
}

// address converts the URL and its parameters. A parameter named :name fills
// the path when the URL holds it, and is a query parameter otherwise.
func (reader *yaakReader) address(source yaakRequest, converted *domain.Request, location string) {
	address := strings.TrimSpace(source.URL)
	for _, parameter := range source.URLParameters {
		if parameter.Name == "" {
			continue
		}
		if name, isPath := strings.CutPrefix(parameter.Name, ":"); isPath && name != "" {
			renamed := awakeVariableName(name)
			if replaced, found := renamePathPlaceholder(address, name, renamed); found {
				address = replaced
				converted.PathParameters = append(converted.PathParameters, domain.PathParameter{
					Name:  renamed,
					Value: reader.text(parameter.Value, location),
				})
				continue
			}
		}
		converted.Parameters = append(converted.Parameters, domain.Parameter{
			Name:    reader.text(parameter.Name, location),
			Value:   reader.text(parameter.Value, location),
			Enabled: parameter.isEnabled(),
		})
	}
	converted.URL = withScheme(reader.text(address, location), converted.Protocol)
}

// renamePathPlaceholder renames the /:name segments of a URL, which end at a
// slash, a question mark, a hash, a colon or the end, as in Yaak.
func renamePathPlaceholder(address string, name string, renamed string) (string, bool) {
	marker := "/:" + name
	found := false
	var builder strings.Builder
	for {
		start := strings.Index(address, marker)
		if start < 0 {
			break
		}
		end := start + len(marker)
		builder.WriteString(address[:start])
		if end == len(address) || strings.ContainsRune("/?#:", rune(address[end])) {
			builder.WriteString("/:" + renamed)
			found = true
		} else {
			builder.WriteString(marker)
		}
		address = address[end:]
	}
	builder.WriteString(address)
	return builder.String(), found
}

// withScheme adds the scheme Yaak would: it accepts a URL without one.
func withScheme(address string, protocol domain.Protocol) string {
	if address == "" || strings.HasPrefix(address, "{{") || strings.Contains(address, "://") {
		return address
	}
	secure := false
	if parsed, err := url.Parse("http://" + address); err == nil {
		host := parsed.Hostname()
		secure = strings.HasSuffix(host, ".app") || strings.HasSuffix(host, ".dev") || strings.HasSuffix(host, ".page")
	}
	scheme := "http"
	if protocol == domain.ProtocolWebSocket {
		scheme = "ws"
	}
	if secure {
		scheme += "s"
	}
	return scheme + "://" + address
}

func (reader *yaakReader) headers(pairs []yaakPair, location string) []domain.Header {
	var headers []domain.Header
	for _, pair := range pairs {
		if strings.TrimSpace(pair.Name) == "" {
			continue
		}
		headers = append(headers, domain.Header{
			Name:    reader.text(pair.Name, location),
			Value:   reader.text(pair.Value, location),
			Enabled: pair.isEnabled(),
		})
	}
	return headers
}

func (reader *yaakReader) body(source yaakRequest, converted *domain.Request, location string) {
	if source.BodyType == nil {
		return
	}
	field := func(name string) string {
		value, _ := source.Body[name].(string)
		return reader.text(value, location)
	}

	switch bodyType := *source.BodyType; bodyType {
	case "", "none":
	case "application/json":
		converted.Body = &domain.Body{Type: domain.BodyJSON, Content: field("text")}
	case "text/xml", "application/xml":
		converted.Body = &domain.Body{Type: domain.BodyXML, Content: field("text")}
	case "graphql":
		reader.graphQL(converted, field)
	case "application/x-www-form-urlencoded":
		converted.Body = &domain.Body{Type: domain.BodyFormURLEncoded, Fields: reader.form(source.Body, location)}
	case "multipart/form-data":
		converted.Body = &domain.Body{Type: domain.BodyMultipart, Fields: reader.form(source.Body, location)}
		// The boundary is only known when the request is sent.
		converted.Headers = slices.DeleteFunc(converted.Headers, func(header domain.Header) bool {
			return strings.EqualFold(header.Name, "Content-Type")
		})
	case "binary":
		converted.Body = &domain.Body{Type: domain.BodyBinary, Content: field("filePath")}
	default:
		converted.Body = &domain.Body{Type: domain.BodyText, Content: field("text")}
	}
}

// graphQL writes the JSON body a GraphQL request sends, or its parameters for
// a GET request.
func (reader *yaakReader) graphQL(converted *domain.Request, field func(string) string) {
	variables := strings.TrimSpace(field("variables"))
	operation := strings.TrimSpace(field("operationName"))

	if strings.EqualFold(converted.Method, domain.MethodGet) {
		for _, parameter := range []domain.Parameter{
			{Name: "query", Value: field("query"), Enabled: true},
			{Name: "variables", Value: variables, Enabled: true},
			{Name: "operationName", Value: operation, Enabled: true},
		} {
			if parameter.Value != "" {
				converted.Parameters = append(converted.Parameters, parameter)
			}
		}
		return
	}

	payload := struct {
		Query         string `json:"query"`
		Variables     any    `json:"variables,omitempty"`
		OperationName string `json:"operationName,omitempty"`
	}{Query: field("query"), OperationName: operation}
	if variables != "" {
		payload.Variables = variables
		if json.Valid([]byte(variables)) {
			payload.Variables = json.RawMessage(variables)
		}
	}
	content, err := marshalReadable(payload)
	if err != nil {
		return
	}
	converted.Body = &domain.Body{Type: domain.BodyJSON, Content: content}
}

func (reader *yaakReader) form(body map[string]any, location string) []domain.Parameter {
	var pairs []yaakPair
	if encoded, err := json.Marshal(body["form"]); err == nil {
		_ = json.Unmarshal(encoded, &pairs)
	}
	fields := make([]domain.Parameter, 0, len(pairs))
	for _, pair := range pairs {
		if pair.Name == "" {
			continue
		}
		value := pair.Value
		if pair.File != "" {
			value = pair.File
			reader.warn("%s: the field %s sends a file, only its path was imported", location, pair.Name)
		}
		fields = append(fields, domain.Parameter{
			Name:    reader.text(pair.Name, location),
			Value:   reader.text(value, location),
			Enabled: pair.isEnabled(),
		})
	}
	return fields
}

// authentication converts the authentication of a model, nil when it
// inherits. A type Awake lacks becomes none, rather than let the request send
// the credentials of its folder.
func (reader *yaakReader) authentication(settings yaakSettings, location string) *domain.Authentication {
	if settings.AuthenticationType == nil || *settings.AuthenticationType == "" {
		return nil
	}
	none := &domain.Authentication{Type: domain.AuthenticationNone}
	if disabled, _ := settings.Authentication["disabled"].(bool); disabled {
		return none
	}
	value := func(name string) string {
		text, _ := settings.Authentication[name].(string)
		return reader.text(text, location)
	}

	switch kind := *settings.AuthenticationType; kind {
	case "none":
		return none
	case "basic":
		return &domain.Authentication{Type: domain.AuthenticationBasic, Username: value("username"), Password: value("password")}
	case "bearer":
		prefix, hasPrefix := settings.Authentication["prefix"].(string)
		if !hasPrefix || strings.TrimSpace(prefix) == "Bearer" {
			return &domain.Authentication{Type: domain.AuthenticationBearer, Token: value("token")}
		}
		return &domain.Authentication{
			Type:     domain.AuthenticationAPIKey,
			Key:      "Authorization",
			Value:    strings.TrimSpace(value("prefix") + " " + value("token")),
			Location: "header",
		}
	case "apikey":
		key := value("key")
		placement := "header"
		if settings.Authentication["location"] == "query" {
			placement = "query"
		} else if key == "" {
			key = "X-Api-Key"
		}
		return &domain.Authentication{Type: domain.AuthenticationAPIKey, Key: key, Value: value("value"), Location: placement}
	case "oauth2":
		return reader.oauth2(settings, value, location)
	default:
		reader.warn("%s: %s authentication is not supported and was not imported", location, kind)
		return none
	}
}

func (reader *yaakReader) oauth2(settings yaakSettings, value func(string) string, location string) *domain.Authentication {
	grantTypes := map[string]domain.OAuth2GrantType{
		"":                   domain.OAuth2GrantAuthorizationCode,
		"authorization_code": domain.OAuth2GrantAuthorizationCode,
		"client_credentials": domain.OAuth2GrantClientCredentials,
		"password":           domain.OAuth2GrantPassword,
	}
	kind, _ := settings.Authentication["grantType"].(string)
	grantType, supported := grantTypes[kind]
	if !supported || settings.Authentication["clientCredentialsMethod"] == "client_assertion" && grantType == domain.OAuth2GrantClientCredentials {
		reader.warn("%s: this OAuth 2 grant is not supported and was not imported", location)
		return &domain.Authentication{Type: domain.AuthenticationNone}
	}

	converted := domain.Authentication{
		Type:             domain.AuthenticationOAuth2,
		GrantType:        grantType,
		ClientID:         value("clientId"),
		ClientSecret:     value("clientSecret"),
		AuthorizationURL: value("authorizationUrl"),
		TokenURL:         value("accessTokenUrl"),
		RedirectURL:      value("redirectUri"),
		Audience:         value("audience"),
		Scopes:           strings.Fields(value("scope")),
	}
	if grantType == domain.OAuth2GrantPassword {
		converted.Username, converted.Password = value("username"), value("password")
	}
	if (domain.Collection{Name: "check", Authentication: &converted}).Validate() != nil {
		reader.warn("%s: the OAuth 2 settings are incomplete and were not imported", location)
		return &domain.Authentication{Type: domain.AuthenticationNone}
	}
	return &converted
}
