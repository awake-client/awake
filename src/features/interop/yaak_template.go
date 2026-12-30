package interop

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
)

// Yaak writes ${[ name ]} where Awake writes {{name}}, and calls functions in
// the same tags, such as ${[ uuid.v4() ]}.
const (
	yaakTagStart = "${["
	yaakTagEnd   = "]}"
)

var (
	awakePlaceholder = regexp.MustCompile(`\{\{\s*(\$?[A-Za-z_][A-Za-z0-9_]*)\s*\}\}`)
	yaakVariable     = regexp.MustCompile(`^[\p{L}\p{N}_][\p{L}\p{N}_.-]*$`)
	yaakCall         = regexp.MustCompile(`^([\p{L}\p{N}_.-]+)\((.*)\)$`)
	yaakArgument     = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_]*)\s*=\s*'([^'\\]*)'`)
	notInVariable    = regexp.MustCompile(`[^A-Za-z0-9_]`)
)

// yaakDynamicValues gives the call that stands for each dynamic variable.
var yaakDynamicValues = map[string]string{
	"$uuid":         "uuid.v4()",
	"$timestamp":    "timestamp.unix()",
	"$timestampMs":  "timestamp.unixMillis()",
	"$isoTimestamp": "timestamp.iso8601()",
	"$date":         "timestamp.format(format='yyyy-MM-dd')",
	"$randomInt":    "random.range(min='0', max='1000', decimals='0')",
}

// fromYaakTemplate converts the tags of a text. It returns the tags that have
// no counterpart, which stay in the text as they are.
func fromYaakTemplate(text string) (string, []string) {
	var builder strings.Builder
	var unsupported []string
	for {
		start := strings.Index(text, yaakTagStart)
		if start < 0 {
			break
		}
		length := yaakTagLength(text[start:])
		if length < 0 {
			break
		}
		tag := text[start : start+length]
		expression := strings.TrimSpace(tag[len(yaakTagStart) : len(tag)-len(yaakTagEnd)])

		builder.WriteString(text[:start])
		if name := awakeExpression(expression); name != "" {
			builder.WriteString("{{" + name + "}}")
		} else {
			builder.WriteString(tag)
			unsupported = append(unsupported, describeYaakTag(expression))
		}
		text = text[start+length:]
	}
	builder.WriteString(text)
	return builder.String(), unsupported
}

// yaakTagLength returns the length of the tag a text starts with, or -1 when
// nothing closes it. A quoted string may hold the closing characters.
func yaakTagLength(text string) int {
	quoted := false
	for index := len(yaakTagStart); index < len(text); index++ {
		switch {
		case quoted && text[index] == '\\':
			index++
		case text[index] == '\'':
			quoted = !quoted
		case !quoted && strings.HasPrefix(text[index:], yaakTagEnd):
			return index + len(yaakTagEnd)
		}
	}
	return -1
}

// awakeExpression returns the variable that stands for the content of a tag,
// or an empty string.
func awakeExpression(expression string) string {
	if yaakVariable.MatchString(expression) {
		return awakeVariableName(expression)
	}
	name, arguments, ok := parseYaakCall(expression)
	if !ok {
		return ""
	}
	for variable, call := range yaakDynamicValues {
		expectedName, expected, _ := parseYaakCall(call)
		if name == expectedName && sameArguments(arguments, expected) {
			return variable
		}
	}
	return ""
}

// parseYaakCall reads a call whose arguments are all plain strings. Empty
// arguments are left out, since Yaak writes those the user did not fill.
func parseYaakCall(expression string) (string, map[string]string, bool) {
	match := yaakCall.FindStringSubmatch(expression)
	if match == nil {
		return "", nil, false
	}
	arguments := map[string]string{}
	for _, argument := range yaakArgument.FindAllStringSubmatch(match[2], -1) {
		if argument[2] != "" {
			arguments[argument[1]] = argument[2]
		}
	}
	rest := yaakArgument.ReplaceAllString(match[2], "")
	return match[1], arguments, strings.Trim(rest, ", ") == ""
}

func sameArguments(first map[string]string, second map[string]string) bool {
	if len(first) != len(second) {
		return false
	}
	for name, value := range first {
		if second[name] != value {
			return false
		}
	}
	return true
}

// describeYaakTag names a tag in a warning, without its arguments: they may
// hold a password.
func describeYaakTag(expression string) string {
	if name, _, isCall := strings.Cut(expression, "("); isCall {
		expression = strings.TrimSpace(name) + "(…)"
	}
	return yaakTagStart + " " + expression + " " + yaakTagEnd
}

// isYaakSecret reports a value Yaak encrypted, which only Yaak can read.
func isYaakSecret(value string) bool {
	return strings.Contains(value, yaakTagStart) && strings.Contains(value, "secure(")
}

// awakeVariableName replaces what the name of a variable cannot hold: Yaak
// also accepts dashes, dots and any letter.
func awakeVariableName(name string) string {
	name = notInVariable.ReplaceAllString(name, "_")
	if name != "" && name[0] >= '0' && name[0] <= '9' {
		name = "_" + name
	}
	return name
}

// toYaakTemplate converts the variables of a text. It returns the dynamic
// variables that have no counterpart, which stay in the text as they are.
func toYaakTemplate(text string) (string, []string) {
	var unsupported []string
	converted := awakePlaceholder.ReplaceAllStringFunc(text, func(placeholder string) string {
		name := awakePlaceholder.FindStringSubmatch(placeholder)[1]
		if strings.HasPrefix(name, "$") {
			call, found := yaakDynamicValues[name]
			if !found {
				unsupported = append(unsupported, placeholder)
				return placeholder
			}
			name = call
		}
		return yaakTagStart + " " + name + " " + yaakTagEnd
	})
	return converted, unsupported
}

// marshalReadable writes indented JSON, leaving <, > and & as they are.
func marshalReadable(value any) (string, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buffer.String(), "\n"), nil
}
