package variables

import (
	"maps"
	"slices"
)

// Secret is a variable a layer declares without its value.
type Secret struct {
	Name string
	// External marks a value kept in a password manager. Reading it may ask
	// the user to unlock a vault, so it is only read when really used.
	External bool
}

// SecretLoader reads the values of the named secrets, leaving out those
// without a value.
type SecretLoader func(names []string) (map[string]string, error)

// SecretLayer returns a layer that declares secrets without reading their
// values, which LoadSecrets adds when they are needed.
func SecretLayer(source string, secrets []Secret, load SecretLoader) Layer {
	return Layer{Source: source, Values: map[string]string{}, Secret: true, declared: secrets, load: load}
}

// LoadSecrets reads the secrets needed selects, except those a stronger layer
// overrides. The values are added to the layers in place, so the maps Maps
// returned earlier see them. Secrets already loaded are not read again.
func LoadSecrets(layers []Layer, needed func(secret Secret) bool) error {
	overridden := map[string]bool{}
	for index := len(layers) - 1; index >= 0; index-- {
		layer := layers[index]
		names := []string{}
		for _, secret := range layer.declared {
			if _, loaded := layer.Values[secret.Name]; loaded || overridden[secret.Name] {
				continue
			}
			if needed(secret) {
				names = append(names, secret.Name)
			} else if secret.External {
				// Not read, but still the value a request would use.
				overridden[secret.Name] = true
			}
		}
		if len(names) > 0 {
			values, err := layer.load(names)
			if err != nil {
				return err
			}
			maps.Copy(layer.Values, values)
		}
		for name := range layer.Values {
			overridden[name] = true
		}
	}
	return nil
}

// KeychainSecrets selects, for LoadSecrets, every secret that can be read
// without opening a password manager.
func KeychainSecrets(secret Secret) bool {
	return !secret.External
}

// SecretNames lists, sorted and once each, the secrets of the layers, whether
// or not their values are loaded.
func SecretNames(layers []Layer) []string {
	names := map[string]bool{}
	for _, layer := range layers {
		if !layer.Secret {
			continue
		}
		for name := range layer.Values {
			names[name] = true
		}
		for _, secret := range layer.declared {
			names[secret.Name] = true
		}
	}
	return sortedNames(names)
}

// UnreadSecrets lists, sorted, the variables whose value is still in a
// password manager. A weaker layer may hold another value under the same name,
// which is not the one a request uses.
func UnreadSecrets(layers []Layer) []string {
	unread := map[string]bool{}
	for _, layer := range layers {
		for _, secret := range layer.declared {
			if secret.External {
				unread[secret.Name] = true
			}
		}
		for name := range layer.Values {
			delete(unread, name)
		}
	}
	return sortedNames(unread)
}

// EffectiveSecretNames lists, sorted, the variables whose value is a secret:
// those a secret layer holds or declares, and no stronger layer overrides.
func EffectiveSecretNames(layers []Layer) []string {
	names := map[string]bool{}
	for _, layer := range layers {
		for name := range layer.Values {
			names[name] = layer.Secret
		}
		for _, secret := range layer.declared {
			names[secret.Name] = true
		}
	}
	maps.DeleteFunc(names, func(_ string, isSecret bool) bool { return !isSecret })
	return slices.Sorted(maps.Keys(names))
}
