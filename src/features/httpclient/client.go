package httpclient

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/awake-client/awake/src/domain"
	"github.com/awake-client/awake/src/shared/variables"
)

const userAgent = "Awake"

// Source supplies the request and the variable layers to execute. The
// application layer implements it so this feature does not depend on the
// internals of the workspace, collections or environments features.
type Source interface {
	LoadRequest(workspaceRoot string, relativePath string) (domain.Request, error)
	// LoadVariableLayers returns the variables visible to a request: the
	// workspace, its collection, then the environment at both levels.
	LoadVariableLayers(workspaceRoot string, requestPath string, environmentFileName string) ([]variables.Layer, error)
}

// HistoryRecorder records executed requests. The application layer supplies
// the implementation so this feature does not depend on the history feature.
type HistoryRecorder interface {
	Record(workspaceRoot string, entry domain.HistoryEntry) error
}

// OAuth2TokenProvider supplies a bearer token for an OAuth 2 request. The
// application layer supplies the implementation so this feature does not
// depend on the OAuth 2 feature.
type OAuth2TokenProvider interface {
	AccessToken(
		workspaceRoot string,
		requestPath string,
		environmentFileName string,
		authentication domain.Authentication,
		layers []map[string]string,
	) (string, error)
}

// OAuth2TokenExpirer is implemented by token providers able to discard a
// token the API rejected, so the client can retry once with a fresh one.
type OAuth2TokenExpirer interface {
	ExpireAccessToken(workspaceRoot string, requestPath string, environmentFileName string)
}

// ScriptRunner runs the JavaScript hooks attached to a request. The
// application layer supplies the implementation so this feature does not
// depend on the scripts feature.
type ScriptRunner interface {
	BeforeRequest(
		script string,
		request *domain.Request,
		variables map[string]string,
		environments domain.EnvironmentResolver,
		execute domain.ScriptRequestExecutor,
		secrets *domain.ScriptSecrets,
	) domain.ScriptOutcome
	AfterResponse(
		script string,
		request domain.Request,
		response domain.ScriptResponse,
		variables map[string]string,
		environments domain.EnvironmentResolver,
		secrets *domain.ScriptSecrets,
	) domain.ScriptOutcome
}

// EnvironmentWriter saves the variables a script stores in an environment and
// finds the environments a script names. The application layer supplies the
// implementation so this feature does not depend on the environments feature.
type EnvironmentWriter interface {
	// ResolveEnvironmentName returns the file name and display name of the
	// environment visible to the request whose file name or display name is
	// name.
	ResolveEnvironmentName(workspaceRoot string, requestPath string, name string) (fileName string, displayName string, err error)
	ApplyEnvironmentChanges(
		workspaceRoot string,
		requestPath string,
		environmentFileName string,
		changes []domain.EnvironmentChange,
	) error
}

// CollectionWriter saves the variables a script stores in the collection of
// the request. The application layer supplies the implementation so this
// feature does not depend on the collections feature.
type CollectionWriter interface {
	ApplyCollectionChanges(workspaceRoot string, requestPath string, changes []domain.CollectionChange) error
}

// Service exposes request execution to the application layer.
type Service struct {
	source        Source
	clients       *clients
	settingsStore settingsStore
	streams       *streamRegistry
	store         *store
	recorder      HistoryRecorder
	oauth2        OAuth2TokenProvider
	scripts       ScriptRunner
	environments  EnvironmentWriter
	collections   CollectionWriter
	plugins       PluginHost
}

// NewService returns an HTTP client service backed by source, with the
// settings saved on this computer.
func NewService(source Source, recorder HistoryRecorder) (*Service, error) {
	responseStore, err := newStore()
	if err != nil {
		return nil, err
	}
	settingsPath, err := defaultSettingsPath()
	if err != nil {
		return nil, err
	}

	service := newServiceWithStore(source, responseStore, recorder)
	service.settingsStore = settingsStore{path: settingsPath}
	service.clients.apply(service.settingsStore.read())
	return service, nil
}

// newServiceWithStore returns a service with the default settings, kept in
// memory only.
func newServiceWithStore(source Source, responseStore *store, recorder HistoryRecorder) *Service {
	return &Service{
		source:   source,
		clients:  newClients(DefaultSettings()),
		streams:  newStreamRegistry(),
		store:    responseStore,
		recorder: recorder,
	}
}

// SetOAuth2Provider connects the OAuth 2 flows to request execution. It is a
// package function rather than a service method, so the provider never crosses
// the Wails bridge.
func SetOAuth2Provider(service *Service, provider OAuth2TokenProvider) {
	service.oauth2 = provider
}

// SetScriptRunner connects the JavaScript hooks to request execution. It is a
// package function rather than a service method, so the runner never crosses
// the Wails bridge.
func SetScriptRunner(service *Service, runner ScriptRunner) {
	service.scripts = runner
}

// SetEnvironmentWriter lets scripts save variables in the selected
// environment. It is a package function rather than a service method, so the
// writer never crosses the Wails bridge.
func SetEnvironmentWriter(service *Service, writer EnvironmentWriter) {
	service.environments = writer
}

// SetCollectionWriter lets scripts save variables in the collection of the
// request. It is a package function rather than a service method, so the
// writer never crosses the Wails bridge.
func SetCollectionWriter(service *Service, writer CollectionWriter) {
	service.collections = writer
}

// Send executes a request and streams its body to the response store.
func (service *Service) Send(workspaceRoot string, requestPath string, environmentFileName string) (Response, error) {
	return service.send(workspaceRoot, requestPath, environmentFileName, sendOptions{
		chain:         []string{requestPath},
		recordHistory: true,
	})
}

// SendForAgent sends a request for a coding agent, whose name is kept in the
// history. It is a package function rather than a service method, so the
// interface cannot send in the name of an agent.
func SendForAgent(service *Service, workspaceRoot string, requestPath string, environmentFileName string, agent string) (Response, error) {
	return service.send(workspaceRoot, requestPath, environmentFileName, sendOptions{
		chain:         []string{requestPath},
		recordHistory: true,
		agent:         agent,
	})
}

// sendOptions adjust one exchange. A script that runs another request uses
// them to bound the nested exchange and to keep it out of the history.
type sendOptions struct {
	// timeout bounds the exchange; zero falls back to the client default.
	timeout time.Duration
	// chain lists the requests already running, outermost first, so a script
	// cannot run a request that is already in progress, nor chain too deep.
	chain []string
	// recordHistory writes the exchange to the request history.
	recordHistory bool
	// agent names the coding agent sending the request, if any.
	agent string
}

func (service *Service) send(workspaceRoot string, requestPath string, environmentFileName string, options sendOptions) (Response, error) {
	request, err := service.source.LoadRequest(workspaceRoot, requestPath)
	if err != nil {
		return Response{}, err
	}

	labeledLayers, err := service.source.LoadVariableLayers(workspaceRoot, requestPath, environmentFileName)
	if err != nil {
		return Response{}, err
	}
	layers := variables.Maps(labeledLayers)
	if err := service.loadSecrets(workspaceRoot, request, labeledLayers, layers, true); err != nil {
		return Response{}, err
	}

	// The environment may choose the authentication of the request; the
	// pre-request script still sees, and can refine, the resulting settings.
	if err := applyEnvironmentAuthentication(&request, layers); err != nil {
		return Response{}, err
	}

	layers, hookLogs := service.runPluginsBeforeRequest(workspaceRoot, &request, labeledLayers, layers)
	environments := service.environmentResolver(workspaceRoot, requestPath)
	layers, preRequestOutcome, err := service.runPreRequest(workspaceRoot, requestPath, environmentFileName, &request, labeledLayers, layers, environments, options)
	if err != nil {
		return Response{}, err
	}
	service.saveEnvironmentChanges(workspaceRoot, requestPath, environmentFileName, &preRequestOutcome)
	service.saveCollectionChanges(workspaceRoot, requestPath, &preRequestOutcome)
	if err := service.loadSecrets(workspaceRoot, request, labeledLayers, layers, true); err != nil {
		return Response{}, err
	}
	layers, dynamicLogs, err := service.addPluginDynamicValues(workspaceRoot, request, layers)
	if err != nil {
		return Response{}, err
	}

	oauth2Token, err := service.oauth2Token(workspaceRoot, requestPath, environmentFileName, request, layers)
	if err != nil {
		return Response{}, err
	}

	ctx, cancel := service.exchangeContext(options.timeout)
	defer cancel()

	httpRequest, authenticationLogs, err := service.buildRequest(ctx, workspaceRoot, request, layers, secretValues(labeledLayers), oauth2Token)
	if err != nil {
		return Response{}, err
	}
	preRequestOutcome = withPluginLogs(preRequestOutcome, hookLogs, dynamicLogs, authenticationLogs)
	sent := captureSentRequest(httpRequest, resolvedAuthentication(request.Authentication))

	_, client, _ := service.clients.current()
	startedAt := time.Now()
	httpResponse, err := client.Do(httpRequest)
	if err != nil {
		return Response{}, sendError(err)
	}

	// A 401 with an OAuth 2 token means the server no longer accepts it,
	// even if it has not expired yet: refresh it and retry once.
	if httpResponse.StatusCode == http.StatusUnauthorized && oauth2Token != "" {
		if expirer, ok := service.oauth2.(OAuth2TokenExpirer); ok {
			expirer.ExpireAccessToken(workspaceRoot, requestPath, environmentFileName)
			if freshToken, tokenErr := service.oauth2Token(workspaceRoot, requestPath, environmentFileName, request, layers); tokenErr == nil && freshToken != oauth2Token {
				if retried, buildErr := buildHTTPRequestWithContext(ctx, request, layers, freshToken); buildErr == nil {
					httpResponse.Body.Close()
					sent = captureSentRequest(retried, resolvedAuthentication(request.Authentication))
					startedAt = time.Now()
					httpResponse, err = client.Do(retried)
					if err != nil {
						return Response{}, sendError(err)
					}
				}
			}
		}
	}
	defer httpResponse.Body.Close()

	response, err := service.captureResponse(httpResponse, time.Since(startedAt))
	if err != nil {
		return Response{}, err
	}

	response.PreRequestOutcome = preRequestOutcome
	layers, afterLogs := service.runPluginsAfterResponse(workspaceRoot, request, response, labeledLayers, layers)
	response.PostResponseOutcome = withPluginLogs(service.runPostResponse(request, response, labeledLayers, layers, environments), afterLogs)
	service.saveEnvironmentChanges(workspaceRoot, requestPath, environmentFileName, &response.PostResponseOutcome)
	service.saveCollectionChanges(workspaceRoot, requestPath, &response.PostResponseOutcome)
	if options.recordHistory {
		response.HistoryWarning = service.recordHistory(workspaceRoot, requestPath, environmentFileName, options.agent, request, sent, response)
	}

	return response, nil
}

// exchangeContext bounds one exchange. A zero timeout keeps the default of the
// HTTP client.
func (service *Service) exchangeContext(timeout time.Duration) (context.Context, context.CancelFunc) {
	if timeout <= 0 {
		return context.WithCancel(context.Background())
	}
	return context.WithTimeout(context.Background(), timeout)
}

// runPreRequest runs the pre-request script, which may run other requests
// through awake.runRequest. It fails when the script needed a secret that could
// not be read.
func (service *Service) runPreRequest(
	workspaceRoot string,
	requestPath string,
	environmentFileName string,
	request *domain.Request,
	labeledLayers []variables.Layer,
	layers []map[string]string,
	environments domain.EnvironmentResolver,
	options sendOptions,
) ([]map[string]string, domain.ScriptOutcome, error) {
	if request.Scripts == nil || strings.TrimSpace(request.Scripts.PreRequest) == "" {
		return layers, domain.ScriptOutcome{}, nil
	}
	if service.scripts == nil {
		return layers, domain.ScriptOutcome{Error: "script runner is not configured"}, nil
	}

	execute := func(path string, timeout time.Duration) (domain.ScriptResponse, error) {
		return service.runScriptRequest(workspaceRoot, path, environmentFileName, timeout, options.chain)
	}

	// The script works on the merged values and the result is appended as the
	// highest precedence layer, so a variable it sets wins over the
	// environment for this request only.
	values := readVariables(labeledLayers, layers)
	secrets := scriptSecrets(labeledLayers, layers)
	var secretError error
	if secrets != nil {
		read := secrets.Read
		secrets.Read = func(name string) (string, error) {
			value, err := read(name)
			if err != nil {
				secretError = err
			}
			return value, err
		}
	}
	outcome := service.scripts.BeforeRequest(request.Scripts.PreRequest, request, values, environments, execute, secrets)
	// A failing script does not stop the request, but one stopped by a secret
	// does: the user has to unlock or approve it first.
	if outcome.Error != "" && secretError != nil {
		return nil, outcome, secretError
	}

	return append(layers, values), outcome, nil
}

// maximumScriptChain bounds how many requests a script may run in a row,
// counting the request the user sent, so a chain of scripts cannot run for
// ever.
const maximumScriptChain = 2

// runScriptRequest runs a request asked for by awake.runRequest and returns
// the response view the script reads. The exchange stays out of the request
// history and its response file is released once the preview is read.
func (service *Service) runScriptRequest(
	workspaceRoot string,
	requestPath string,
	environmentFileName string,
	timeout time.Duration,
	chain []string,
) (domain.ScriptResponse, error) {
	path, err := scriptRequestPath(requestPath)
	if err != nil {
		return domain.ScriptResponse{}, err
	}
	// The timeout of a nested request cannot exceed the one in Settings,
	// which bounds every exchange.
	if maximum := service.Settings().timeout(); timeout > maximum {
		return domain.ScriptResponse{}, fmt.Errorf(
			"awake.runRequest: timeout is at most %d milliseconds",
			maximum.Milliseconds(),
		)
	}
	for _, running := range chain {
		if normalizeScriptPath(running) == path {
			return domain.ScriptResponse{}, fmt.Errorf("awake.runRequest: %s is already running", path)
		}
	}
	if len(chain) >= maximumScriptChain {
		return domain.ScriptResponse{}, fmt.Errorf(
			"awake.runRequest: %s is too deep; a script may run a request, but that request cannot run another one through its own script",
			path,
		)
	}

	response, err := service.send(workspaceRoot, path, environmentFileName, sendOptions{
		timeout: timeout,
		chain:   append(append([]string(nil), chain...), path),
	})
	if err != nil {
		return domain.ScriptResponse{}, fmt.Errorf("awake.runRequest %s: %w", path, err)
	}
	defer service.Close(response.ID)

	return domain.ScriptResponse{
		StatusCode:           response.StatusCode,
		Status:               response.Status,
		Headers:              response.Headers,
		Body:                 response.Preview,
		Encoding:             response.Encoding,
		DurationMilliseconds: response.DurationMilliseconds,
	}, nil
}

// scriptRequestPath checks and normalizes the workspace-relative path a script
// uses, such as "collections/auth/login.yaml".
func scriptRequestPath(requestPath string) (string, error) {
	path := normalizeScriptPath(requestPath)
	if !strings.HasSuffix(path, ".yaml") {
		return "", fmt.Errorf(
			"awake.runRequest: %q is not a request path; use the workspace-relative path, such as collections/auth/login.yaml",
			requestPath,
		)
	}
	return path, nil
}

// normalizeScriptPath accepts the separators and the leading "./" a script
// may write, so a path compares equal to the one the workspace stores.
func normalizeScriptPath(requestPath string) string {
	path := filepath.ToSlash(strings.TrimSpace(requestPath))
	return strings.TrimPrefix(path, "./")
}

func (service *Service) runPostResponse(request domain.Request, response Response, labeledLayers []variables.Layer, layers []map[string]string, environments domain.EnvironmentResolver) domain.ScriptOutcome {
	if request.Scripts == nil || strings.TrimSpace(request.Scripts.PostResponse) == "" {
		return domain.ScriptOutcome{}
	}
	if service.scripts == nil {
		return domain.ScriptOutcome{Error: "script runner is not configured"}
	}

	return service.scripts.AfterResponse(
		request.Scripts.PostResponse,
		request,
		domain.ScriptResponse{
			StatusCode:           response.StatusCode,
			Status:               response.Status,
			Headers:              response.Headers,
			Body:                 response.Preview,
			Encoding:             response.Encoding,
			DurationMilliseconds: response.DurationMilliseconds,
		},
		readVariables(labeledLayers, layers),
		environments,
		scriptSecrets(labeledLayers, layers),
	)
}

// noEnvironmentMessage explains why awake.environment changes were dropped.
const noEnvironmentMessage = "no environment is selected, so the changes to the selected environment were not saved"

// saveEnvironmentChanges writes what a script stored with awake.environment
// and awake.environments, grouped by environment, and reports a failure on
// the outcome rather than failing the request.
func (service *Service) saveEnvironmentChanges(workspaceRoot string, requestPath string, environmentFileName string, outcome *domain.ScriptOutcome) {
	if len(outcome.EnvironmentChanges) == 0 {
		return
	}
	if service.environments == nil {
		outcome.EnvironmentError = "environment writer is not configured"
		return
	}

	order := make([]string, 0)
	groups := make(map[string][]domain.EnvironmentChange)
	for _, change := range outcome.EnvironmentChanges {
		target := change.Environment
		if target == "" {
			target = environmentFileName
		}
		if _, seen := groups[target]; !seen {
			order = append(order, target)
		}
		groups[target] = append(groups[target], change)
	}

	failures := make([]string, 0)
	for _, target := range order {
		if target == "" {
			failures = append(failures, noEnvironmentMessage)
			continue
		}
		if err := service.environments.ApplyEnvironmentChanges(workspaceRoot, requestPath, target, groups[target]); err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", target, err))
		}
	}
	outcome.EnvironmentError = strings.Join(failures, "; ")
}

// saveCollectionChanges writes what a script stored with awake.collection,
// and reports a failure on the outcome rather than failing the request.
func (service *Service) saveCollectionChanges(workspaceRoot string, requestPath string, outcome *domain.ScriptOutcome) {
	if len(outcome.CollectionChanges) == 0 {
		return
	}
	if service.collections == nil {
		outcome.CollectionError = "collection writer is not configured"
		return
	}
	if err := service.collections.ApplyCollectionChanges(workspaceRoot, requestPath, outcome.CollectionChanges); err != nil {
		outcome.CollectionError = err.Error()
	}
}

// environmentResolver lets scripts open other environments by name.
func (service *Service) environmentResolver(workspaceRoot string, requestPath string) domain.EnvironmentResolver {
	if service.environments == nil {
		return nil
	}
	return scriptEnvironments{service: service, workspaceRoot: workspaceRoot, requestPath: requestPath}
}

type scriptEnvironments struct {
	service       *Service
	workspaceRoot string
	requestPath   string
}

func (environments scriptEnvironments) ResolveEnvironment(name string) (domain.ScriptEnvironment, error) {
	fileName, displayName, err := environments.service.environments.ResolveEnvironmentName(environments.workspaceRoot, environments.requestPath, name)
	if err != nil {
		return domain.ScriptEnvironment{}, err
	}
	layers, err := environments.service.source.LoadVariableLayers(environments.workspaceRoot, environments.requestPath, fileName)
	if err != nil {
		return domain.ScriptEnvironment{}, err
	}
	if err := variables.LoadSecrets(layers, variables.KeychainSecrets); err != nil {
		return domain.ScriptEnvironment{}, err
	}
	return domain.ScriptEnvironment{
		FileName:  fileName,
		Name:      displayName,
		Variables: readVariables(layers, variables.Maps(layers)),
		Secrets:   scriptSecrets(layers, variables.Maps(layers)),
	}, nil
}

func mergeLayers(layers []map[string]string) map[string]string {
	merged := make(map[string]string)
	for _, layer := range layers {
		for name, value := range layer {
			merged[name] = value
		}
	}
	return merged
}

func (service *Service) oauth2Token(
	workspaceRoot string,
	requestPath string,
	environmentFileName string,
	request domain.Request,
	layers []map[string]string,
) (string, error) {
	authentication := resolvedAuthentication(request.Authentication)
	if authentication.Type != domain.AuthenticationOAuth2 || authentication.GrantType == "" {
		// A static OAuth 2 token or another authentication type needs no
		// exchange.
		return "", nil
	}
	if service.oauth2 == nil {
		return "", ErrOAuth2AuthorizationRequired
	}

	return service.oauth2.AccessToken(
		workspaceRoot,
		requestPath,
		environmentFileName,
		authentication,
		layers,
	)
}

func (service *Service) recordHistory(workspaceRoot string, requestPath string, environmentFileName string, agent string, request domain.Request, sent sentRequest, response Response) string {
	if service.recorder == nil {
		return ""
	}

	err := service.recorder.Record(workspaceRoot, domain.HistoryEntry{
		RequestPath:          requestPath,
		RequestName:          request.Name,
		Method:               sent.method,
		URL:                  sent.url,
		StatusCode:           response.StatusCode,
		DurationMilliseconds: response.DurationMilliseconds,
		SizeBytes:            response.Size,
		Environment:          environmentFileName,
		Agent:                agent,
		Exchange:             exchangeOf(sent, response),
	})
	if err != nil {
		return err.Error()
	}

	return ""
}

// ReadChunk returns a slice of a stored response body.
func (service *Service) ReadChunk(identifier string, offset int64, length int) (Chunk, error) {
	return service.store.readChunk(identifier, offset, length)
}

// Close releases a stored response and its temporary file.
func (service *Service) Close(identifier string) error {
	return service.store.delete(identifier)
}

func (service *Service) captureResponse(httpResponse *http.Response, duration time.Duration) (Response, error) {
	temporaryFile, err := service.store.temporaryFile()
	if err != nil {
		return Response{}, fmt.Errorf("store response: %w", err)
	}
	temporaryPath := temporaryFile.Name()

	keepFile := false
	defer func() {
		temporaryFile.Close()
		if !keepFile {
			_ = os.Remove(temporaryPath)
		}
	}()

	downloadStartedAt := time.Now()
	limitedReader := io.LimitReader(httpResponse.Body, MaximumBodySize+1)
	written, err := io.Copy(temporaryFile, limitedReader)
	if err != nil {
		return Response{}, fmt.Errorf("read response body: %w", err)
	}
	downloadDuration := time.Since(downloadStartedAt)

	truncated := written > MaximumBodySize
	if truncated {
		written = MaximumBodySize
		if err := temporaryFile.Truncate(written); err != nil {
			return Response{}, fmt.Errorf("truncate response body: %w", err)
		}
	}

	if err := temporaryFile.Close(); err != nil {
		return Response{}, fmt.Errorf("close response body: %w", err)
	}

	preview, err := readPreview(temporaryPath, written)
	if err != nil {
		return Response{}, err
	}

	contentType := httpResponse.Header.Get("Content-Type")
	textual := isTextual(contentType, preview)
	encoding := "utf-8"
	if !textual || (len(preview) > 0 && !utf8.Valid(preview)) {
		encoding = "base64"
	}

	identifier, err := service.store.register(temporaryPath, contentType, encoding, written)
	if err != nil {
		return Response{}, err
	}
	keepFile = true

	return Response{
		ID:                   identifier,
		StatusCode:           httpResponse.StatusCode,
		Status:               httpResponse.Status,
		Headers:              httpResponse.Header,
		DurationMilliseconds: duration.Milliseconds(),
		DownloadMilliseconds: downloadDuration.Milliseconds(),
		Size:                 written,
		ContentType:          contentType,
		Preview:              encodeBytes(preview, encoding),
		Encoding:             encoding,
		Truncated:            truncated,
	}, nil
}

func readPreview(path string, size int64) ([]byte, error) {
	length := size
	if length > PreviewSize {
		length = PreviewSize
	}
	if length == 0 {
		return []byte{}, nil
	}

	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open response body: %w", err)
	}
	defer file.Close()

	buffer := make([]byte, length)
	read, err := io.ReadFull(file, buffer)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return nil, fmt.Errorf("read response preview: %w", err)
	}

	return buffer[:read], nil
}

func buildHTTPRequestWithContext(parent context.Context, request domain.Request, layers []map[string]string, oauth2Token string) (*http.Request, error) {
	withPath, err := replacePathParameters(request, layers)
	if err != nil {
		return nil, err
	}
	rawURL, err := interpolate(withPath, layers)
	if err != nil {
		return nil, err
	}

	parsedURL, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("parse request URL: %w", err)
	}

	query := parsedURL.Query()

	for _, parameter := range request.Parameters {
		if !parameter.Enabled {
			continue
		}

		name, err := interpolate(parameter.Name, layers)
		if err != nil {
			return nil, err
		}
		value, err := interpolate(parameter.Value, layers)
		if err != nil {
			return nil, err
		}

		query.Add(name, value)
	}

	authentication := resolvedAuthentication(request.Authentication)

	bodyReader, contentType, err := buildBody(request.Body, layers)
	if err != nil {
		return nil, err
	}

	if authentication.Type == domain.AuthenticationAPIKey &&
		authentication.Location == "query" {
		key, err := interpolate(authentication.Key, layers)
		if err != nil {
			return nil, err
		}
		value, err := interpolate(authentication.Value, layers)
		if err != nil {
			return nil, err
		}
		query.Set(key, value)
	}

	parsedURL.RawQuery = query.Encode()

	httpRequest, err := http.NewRequestWithContext(parent, request.Method, parsedURL.String(), bodyReader)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}

	for _, header := range request.Headers {
		if !header.Enabled {
			continue
		}

		name, err := interpolate(header.Name, layers)
		if err != nil {
			return nil, err
		}
		value, err := interpolate(header.Value, layers)
		if err != nil {
			return nil, err
		}

		httpRequest.Header.Set(name, value)
	}

	if httpRequest.Header.Get("User-Agent") == "" {
		httpRequest.Header.Set("User-Agent", userAgent)
	}
	if contentType != "" && httpRequest.Header.Get("Content-Type") == "" {
		httpRequest.Header.Set("Content-Type", contentType)
	}

	if err := applyAuthentication(httpRequest, authentication, layers, oauth2Token); err != nil {
		return nil, err
	}

	return httpRequest, nil
}

func resolvedAuthentication(authentication *domain.Authentication) domain.Authentication {
	if authentication == nil {
		return domain.Authentication{Type: domain.AuthenticationNone}
	}
	if authentication.Type == domain.AuthenticationInherit {
		// The application layer replaces inherited authentication with the one
		// of the closest folder or collection before the request is sent.
		return domain.Authentication{Type: domain.AuthenticationNone}
	}
	return *authentication
}

func applyAuthentication(httpRequest *http.Request, authentication domain.Authentication, layers []map[string]string, oauth2Token string) error {
	switch authentication.Type {
	case domain.AuthenticationBasic:
		username, err := interpolate(authentication.Username, layers)
		if err != nil {
			return err
		}
		password, err := interpolate(authentication.Password, layers)
		if err != nil {
			return err
		}
		httpRequest.SetBasicAuth(username, password)

	case domain.AuthenticationBearer:
		token, err := interpolate(authentication.Token, layers)
		if err != nil {
			return err
		}
		httpRequest.Header.Set("Authorization", "Bearer "+token)

	case domain.AuthenticationOAuth2:
		// Requests written before the flows existed carry a static token.
		if authentication.GrantType == "" {
			token, err := interpolate(authentication.Token, layers)
			if err != nil {
				return err
			}
			httpRequest.Header.Set("Authorization", "Bearer "+token)
			return nil
		}
		if oauth2Token == "" {
			return ErrOAuth2AuthorizationRequired
		}
		httpRequest.Header.Set("Authorization", "Bearer "+oauth2Token)

	case domain.AuthenticationAPIKey:
		if authentication.Location == "query" {
			// Already added to the query string while building the URL.
			return nil
		}

		key, err := interpolate(authentication.Key, layers)
		if err != nil {
			return err
		}
		value, err := interpolate(authentication.Value, layers)
		if err != nil {
			return err
		}
		httpRequest.Header.Set(key, value)
	}

	return nil
}

func buildBody(body *domain.Body, layers []map[string]string) (io.Reader, string, error) {
	if body == nil || body.Type == domain.BodyNone {
		return nil, "", nil
	}

	if body.Type == domain.BodyMultipart || body.Type == domain.BodyBinary {
		return nil, "", fmt.Errorf("%w: %s", ErrUnsupportedBody, body.Type)
	}
	if body.Type == domain.BodyFormURLEncoded {
		normalized := *body
		normalized.NormalizeForm()
		content, err := encodeForm(normalized.Fields, layers)
		if err != nil {
			return nil, "", err
		}
		return strings.NewReader(content), defaultContentType(body.Type), nil
	}

	content, err := interpolate(body.Content, layers)
	if err != nil {
		return nil, "", err
	}

	return strings.NewReader(content), defaultContentType(body.Type), nil
}

// replacePathParameters fills the :name placeholders of the URL before its
// variables are resolved. Each value is resolved then escaped for where it
// stands, a path segment or a query value, so it can neither add segments or
// fields nor be read as a variable.
func replacePathParameters(request domain.Request, layers []map[string]string) (string, error) {
	values := make(map[string]string, len(request.PathParameters))
	for _, parameter := range request.PathParameters {
		values[parameter.Name] = parameter.Value
	}

	return domain.ReplacePathParameters(request.URL, func(placeholder domain.URLPlaceholder) (string, error) {
		value, found := values[placeholder.Name]
		if !found || strings.TrimSpace(value) == "" {
			return "", fmt.Errorf("%w: %s", ErrMissingPathParameter, placeholder.Name)
		}
		resolved, err := interpolate(value, layers)
		if err != nil {
			return "", err
		}
		if placeholder.InQuery {
			return url.QueryEscape(resolved), nil
		}
		return url.PathEscape(resolved), nil
	})
}

// encodeForm encodes the enabled fields in order, each after its variables
// are resolved, so a value holding & or = stays one field.
func encodeForm(fields []domain.Parameter, layers []map[string]string) (string, error) {
	parts := make([]string, 0, len(fields))
	for _, field := range fields {
		if !field.Enabled || strings.TrimSpace(field.Name) == "" {
			continue
		}
		name, err := interpolate(field.Name, layers)
		if err != nil {
			return "", err
		}
		value, err := interpolate(field.Value, layers)
		if err != nil {
			return "", err
		}
		parts = append(parts, url.QueryEscape(name)+"="+url.QueryEscape(value))
	}
	return strings.Join(parts, "&"), nil
}

func defaultContentType(bodyType domain.BodyType) string {
	switch bodyType {
	case domain.BodyJSON:
		return "application/json"
	case domain.BodyText:
		return "text/plain"
	case domain.BodyXML:
		return "application/xml"
	case domain.BodyFormURLEncoded:
		return "application/x-www-form-urlencoded"
	default:
		return ""
	}
}

func interpolate(value string, layers []map[string]string) (string, error) {
	return variables.Interpolate(value, layers...)
}

func isTextual(contentType string, preview []byte) bool {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err == nil && mediaType != "" {
		if strings.HasPrefix(mediaType, "text/") {
			return true
		}
		switch mediaType {
		case "application/json", "application/xml", "application/javascript",
			"application/x-www-form-urlencoded", "application/yaml",
			"application/x-yaml", "application/graphql":
			return true
		}
		if strings.HasSuffix(mediaType, "+json") || strings.HasSuffix(mediaType, "+xml") {
			return true
		}
		return false
	}

	if len(preview) == 0 {
		return true
	}

	return strings.HasPrefix(http.DetectContentType(preview), "text/")
}
