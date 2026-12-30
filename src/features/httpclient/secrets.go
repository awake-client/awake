package httpclient

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/awake-client/awake/src/domain"
	"github.com/awake-client/awake/src/shared/variables"
)

// loadSecrets reads the secrets a request needs into its layers. It is called
// once before the hooks and the pre-request script, and again after them,
// since they may add placeholders. Only the placeholders count, unless code
// that may read any variable takes part: runsScripts tells whether the
// scripts of the request run.
func (service *Service) loadSecrets(workspaceRoot string, request domain.Request, labeledLayers []variables.Layer, runsScripts bool) error {
	if len(variables.SecretNames(labeledLayers)) == 0 {
		return nil
	}
	if (runsScripts && hasScripts(request)) || service.pluginsReadSecrets(workspaceRoot, request) {
		return variables.LoadSecrets(labeledLayers, variables.AllSecrets)
	}

	template, err := json.Marshal(request)
	if err != nil {
		return fmt.Errorf("read the placeholders of the request: %w", err)
	}
	names := append(variables.ReferencedNames(string(template)), domain.AuthTypeVariable, domain.GrantTypeVariable)
	return variables.LoadSecrets(labeledLayers, func(name string) bool { return slices.Contains(names, name) })
}

func hasScripts(request domain.Request) bool {
	return request.Scripts != nil &&
		strings.TrimSpace(request.Scripts.PreRequest+request.Scripts.PostResponse) != ""
}

// pluginsReadSecrets reports whether a plugin needs every secret: a hook that
// may read them, or an authentication, which checks that the request does not
// carry the value of a secret its plugin may not see.
func (service *Service) pluginsReadSecrets(workspaceRoot string, request domain.Request) bool {
	if service.plugins == nil {
		return false
	}
	_, _, isPlugin := resolvedAuthentication(request.Authentication).Type.PluginContribution()
	return isPlugin || service.plugins.HooksReadSecrets(workspaceRoot)
}
