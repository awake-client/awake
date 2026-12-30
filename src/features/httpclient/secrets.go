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
// since they may add placeholders. layers holds the maps of labeledLayers,
// then the values hooks and scripts set, which win over secrets.
//
// The placeholders of the request tell which secrets it needs. When code that
// may read any variable takes part, every secret of the keychain is read too;
// those of a password manager never are. runsScripts tells whether the scripts
// of the request run.
func (service *Service) loadSecrets(
	workspaceRoot string,
	request domain.Request,
	labeledLayers []variables.Layer,
	layers []map[string]string,
	runsScripts bool,
) error {
	if len(variables.SecretNames(labeledLayers)) == 0 {
		return nil
	}
	readsAny := (runsScripts && hasScripts(request)) || service.pluginsReadSecrets(workspaceRoot, request)

	// Placeholders are not replaced in scripts.
	request.Scripts = nil
	template, err := json.Marshal(request)
	if err != nil {
		return fmt.Errorf("read the placeholders of the request: %w", err)
	}
	referenced := append(variables.ReferencedNames(string(template)), domain.AuthTypeVariable, domain.GrantTypeVariable)
	added := mergeLayers(layers[len(labeledLayers):])

	return variables.LoadSecrets(labeledLayers, func(secret variables.Secret) bool {
		if readsAny && !secret.External {
			return true
		}
		_, overridden := added[secret.Name]
		return !overridden && slices.Contains(referenced, secret.Name)
	})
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

// unreadSecrets lists the variables whose value is still in a password
// manager and that no hook or script replaced.
func unreadSecrets(labeledLayers []variables.Layer, layers []map[string]string) []string {
	added := mergeLayers(layers[len(labeledLayers):])
	return slices.DeleteFunc(variables.UnreadSecrets(labeledLayers), func(name string) bool {
		_, overridden := added[name]
		return overridden
	})
}

// readVariables merges the variables whose value is known. An unread secret is
// left out, rather than showing the weaker value it overrides.
func readVariables(labeledLayers []variables.Layer, layers []map[string]string) map[string]string {
	merged := mergeLayers(layers)
	for _, name := range unreadSecrets(labeledLayers, layers) {
		delete(merged, name)
	}
	return merged
}

// scriptSecrets lets a script read, when it uses them, the secrets that are
// still in a password manager.
func scriptSecrets(labeledLayers []variables.Layer, layers []map[string]string) *domain.ScriptSecrets {
	names := unreadSecrets(labeledLayers, layers)
	if len(names) == 0 {
		return nil
	}
	return &domain.ScriptSecrets{
		Names: names,
		Read: func(name string) (string, error) {
			err := variables.LoadSecrets(labeledLayers, func(secret variables.Secret) bool { return secret.Name == name })
			if err != nil {
				return "", err
			}
			value, found := mergeLayers(variables.Maps(labeledLayers))[name]
			if !found {
				return "", &variables.MissingVariablesError{Names: []string{name}}
			}
			return value, nil
		},
	}
}
