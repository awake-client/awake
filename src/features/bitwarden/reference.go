package bitwarden

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// Only identifiers are accepted: bw would search for anything else, and a name
// can match several items.
var itemIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

const customFieldPrefix = "field/"

// reference is a parsed bitwarden://<item id>/<value>.
type reference struct {
	itemID string
	// value is password, username or notes, unless customField is set.
	value       string
	customField string
}

// escapeFieldName writes a name so that it holds no space or comma, which
// references do not accept.
func escapeFieldName(name string) string {
	return strings.ReplaceAll(url.PathEscape(name), ",", "%2C")
}

func parseReference(text string) (reference, error) {
	path, found := strings.CutPrefix(text, Scheme+"://")
	itemID, value, hasValue := strings.Cut(path, "/")
	if !found || !hasValue || !itemIDPattern.MatchString(itemID) {
		return reference{}, ErrInvalidReference
	}

	parsed := reference{itemID: strings.ToLower(itemID)}
	if encoded, isCustom := strings.CutPrefix(value, customFieldPrefix); isCustom {
		name, err := url.PathUnescape(encoded)
		if err != nil || name == "" {
			return reference{}, ErrInvalidReference
		}
		parsed.customField = name
		return parsed, nil
	}
	switch value {
	case "password", "username", "notes":
		parsed.value = value
		return parsed, nil
	default:
		return reference{}, ErrInvalidReference
	}
}

// valueOf reads what the reference points to. An empty value is an error: it
// is more likely the wrong reference than an empty secret.
func (reference reference) valueOf(content item) (string, error) {
	value, name := "", reference.value
	switch {
	case reference.customField != "":
		name = reference.customField
		for _, field := range content.Fields {
			if field.Name == reference.customField {
				value = field.Value
				break
			}
		}
	case reference.value == "password":
		value = content.Login.Password
	case reference.value == "username":
		value = content.Login.Username
	case reference.value == "notes":
		value = content.Notes
	}
	if value == "" {
		return "", fmt.Errorf("%w: %s", ErrFieldNotFound, name)
	}
	return value, nil
}
