package httpclient

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"github.com/awake-client/awake/src/shared/variables"
)

// CopyFormat is a way to write a request outside of Awake.
type CopyFormat string

const (
	// CopyFormatCurl is a curl command for a POSIX shell.
	CopyFormatCurl CopyFormat = "curl"
	// CopyFormatFetch is a fetch call for the console of a browser.
	CopyFormatFetch CopyFormat = "fetch"
	// CopyFormatNode is a script for Node.js 18 or later, without dependency.
	CopyFormatNode CopyFormat = "node"
)

// CopyAs returns the request in the given format, with its variables,
// headers, authentication and body resolved as Send would. Pre-request scripts
// are not run, since they may save variables in an environment; the
// beforeRequest hooks of plugins, which save nothing, are. An OAuth 2
// token is obtained as for Send, so a flow that needs the user must be
// authorized first.
func (service *Service) CopyAs(workspaceRoot string, requestPath string, environmentFileName string, format CopyFormat) (string, error) {
	request, err := service.source.LoadRequest(workspaceRoot, requestPath)
	if err != nil {
		return "", err
	}

	labeledLayers, err := service.source.LoadVariableLayers(workspaceRoot, requestPath, environmentFileName)
	if err != nil {
		return "", err
	}
	layers := variables.Maps(labeledLayers)
	if err := service.loadSecrets(workspaceRoot, request, labeledLayers, layers, false); err != nil {
		return "", err
	}

	// The environment may choose the authentication of the request, as for
	// Send. Pre-request scripts are skipped, since they may save variables.
	if err := applyEnvironmentAuthentication(&request, layers); err != nil {
		return "", err
	}
	layers, _ = service.runPluginsBeforeRequest(workspaceRoot, &request, labeledLayers, layers)
	if err := service.loadSecrets(workspaceRoot, request, labeledLayers, layers, false); err != nil {
		return "", err
	}

	oauth2Token, err := service.oauth2Token(workspaceRoot, requestPath, environmentFileName, request, layers)
	if err != nil {
		return "", err
	}

	// Plugins compute their placeholders and sign the request, so the copy
	// reproduces what Send would put on the wire.
	layers, _, err = service.addPluginDynamicValues(workspaceRoot, request, layers)
	if err != nil {
		return "", err
	}
	httpRequest, _, err := service.buildRequest(context.Background(), workspaceRoot, request, layers, secretValues(labeledLayers), oauth2Token)
	if err != nil {
		return "", err
	}

	switch format {
	case CopyFormatCurl:
		return formatCurl(httpRequest)
	case CopyFormatFetch:
		return formatFetch(httpRequest)
	case CopyFormatNode:
		return formatNode(httpRequest)
	default:
		return "", fmt.Errorf("unknown copy format %q", format)
	}
}

func readRequestBody(httpRequest *http.Request) (string, error) {
	if httpRequest.Body == nil {
		return "", nil
	}
	defer httpRequest.Body.Close()

	content, err := io.ReadAll(httpRequest.Body)
	if err != nil {
		return "", fmt.Errorf("read request body: %w", err)
	}
	return string(content), nil
}
