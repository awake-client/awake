package variables

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

var placeholderPattern = regexp.MustCompile(`\{\{\s*(\$?[A-Za-z_][A-Za-z0-9_]*)\s*\}\}`)

// MissingVariablesError lists the variables referenced by a template but not
// defined in any layer.
type MissingVariablesError struct {
	Names []string
}

func (missingError *MissingVariablesError) Error() string {
	return fmt.Sprintf("missing variables: %s", strings.Join(missingError.Names, ", "))
}

// Interpolate replaces {{variable}} placeholders using the provided layers,
// and {{$name}} placeholders with a freshly generated dynamic value. A {{$name}}
// that is not built in is looked up in the layers, where the values computed
// by plugins are added. Layers are ordered from lowest to highest precedence.
// It fails instead of leaving an undefined placeholder behind.
func Interpolate(input string, layers ...map[string]string) (string, error) {
	values := make(map[string]string)
	for _, layer := range layers {
		for name, value := range layer {
			values[name] = value
		}
	}

	missing := make(map[string]bool)

	result := placeholderPattern.ReplaceAllStringFunc(input, func(placeholder string) string {
		matches := placeholderPattern.FindStringSubmatch(placeholder)
		name := matches[1]

		if strings.HasPrefix(name, DynamicPrefix) {
			if value, found := resolveDynamic(name); found {
				return value
			}
			if value, found := values[name]; found {
				return value
			}
			missing[name] = true
			return placeholder
		}

		value, found := values[name]
		if !found {
			missing[name] = true
			return placeholder
		}

		return value
	})

	if len(missing) > 0 {
		names := make([]string, 0, len(missing))
		for name := range missing {
			names = append(names, name)
		}
		sort.Strings(names)
		return "", &MissingVariablesError{Names: names}
	}

	return result, nil
}

// ExternalDynamicNames lists, sorted and once each, the {{$name}} placeholders
// of text that are not built in, so the caller can ask plugins for them.
func ExternalDynamicNames(text string) []string {
	seen := map[string]bool{}
	for _, matches := range placeholderPattern.FindAllStringSubmatch(text, -1) {
		name := matches[1]
		if !strings.HasPrefix(name, DynamicPrefix) || seen[name] {
			continue
		}
		if _, builtIn := resolveDynamic(name); builtIn {
			continue
		}
		seen[name] = true
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// ReferencedNames lists, sorted and once each, the {{name}} placeholders of
// text, leaving out the {{$name}} dynamic ones.
func ReferencedNames(text string) []string {
	seen := map[string]bool{}
	for _, matches := range placeholderPattern.FindAllStringSubmatch(text, -1) {
		if name := matches[1]; !strings.HasPrefix(name, DynamicPrefix) {
			seen[name] = true
		}
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
