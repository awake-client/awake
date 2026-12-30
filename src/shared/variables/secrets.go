package variables

import "maps"

// SecretLoader reads the values of the named secrets, leaving out those
// without a value.
type SecretLoader func(names []string) (map[string]string, error)

// SecretLayer returns a layer that declares names without reading their
// values, which LoadSecrets adds when they are needed.
func SecretLayer(source string, names []string, load SecretLoader) Layer {
	return Layer{Source: source, Values: map[string]string{}, Secret: true, declared: names, load: load}
}

// LoadSecrets reads the secrets needed selects, except those a stronger layer
// overrides. The values are added to the layers in place, so the maps Maps
// returned earlier see them. Secrets already loaded are not read again.
func LoadSecrets(layers []Layer, needed func(name string) bool) error {
	overridden := map[string]bool{}
	for index := len(layers) - 1; index >= 0; index-- {
		layer := layers[index]
		names := []string{}
		for _, name := range layer.declared {
			if _, loaded := layer.Values[name]; !loaded && !overridden[name] && needed(name) {
				names = append(names, name)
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

// AllSecrets selects every secret for LoadSecrets.
func AllSecrets(string) bool {
	return true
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
		for _, name := range layer.declared {
			names[name] = true
		}
	}
	return sortedNames(names)
}
