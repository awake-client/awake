package httpclient

import (
	"errors"
	"fmt"
	"net/http"
	"net/textproto"
	"sort"
	"strings"
	"unicode/utf8"
)

var (
	errFetchBody = errors.New("fetch cannot send a body with a GET or HEAD request: copy it as cURL instead")
	errFetchText = errors.New("the body is not text: it cannot be copied as JavaScript")
)

// browserHeaders are set by the browser itself: a page that gives them to
// fetch is ignored, or sends a needless preflight request.
var browserHeaders = map[string]bool{
	"Accept-Charset":    true,
	"Accept-Encoding":   true,
	"Connection":        true,
	"Content-Length":    true,
	"Cookie":            true,
	"Date":              true,
	"Host":              true,
	"Keep-Alive":        true,
	"Origin":            true,
	"Referer":           true,
	"Te":                true,
	"Trailer":           true,
	"Transfer-Encoding": true,
	"Upgrade":           true,
	"User-Agent":        true,
	"Via":               true,
}

// formatFetch writes a fetch call for the console of a browser. The browser
// sends its own cookies in place of those of the request.
func formatFetch(httpRequest *http.Request) (string, error) {
	headers := httpRequest.Header.Clone()
	hasCookies := headers.Get("Cookie") != ""
	for name := range headers {
		canonical := textproto.CanonicalMIMEHeaderKey(name)
		if browserHeaders[canonical] || strings.HasPrefix(canonical, "Sec-") || strings.HasPrefix(canonical, "Proxy-") {
			delete(headers, name)
		}
	}

	call, err := fetchCall(httpRequest, headers, hasCookies)
	if err != nil {
		return "", err
	}
	return call + ";", nil
}

// formatNode writes a script that sends the request and prints the response.
func formatNode(httpRequest *http.Request) (string, error) {
	call, err := fetchCall(httpRequest, httpRequest.Header.Clone(), false)
	if err != nil {
		return "", err
	}
	return "const response = await " + call + ";\n\n" +
		"console.log(response.status, response.statusText);\n" +
		"console.log(await response.text());\n", nil
}

func fetchCall(httpRequest *http.Request, headers http.Header, withCookies bool) (string, error) {
	body, err := readRequestBody(httpRequest)
	if err != nil {
		return "", err
	}
	if body != "" && (httpRequest.Method == http.MethodGet || httpRequest.Method == http.MethodHead) {
		return "", errFetchBody
	}
	if !utf8.ValidString(body) {
		return "", errFetchText
	}

	// fetch refuses credentials in the URL, which Go and curl send as basic
	// authentication.
	target := *httpRequest.URL
	if target.User != nil {
		if headers.Get("Authorization") == "" {
			password, _ := target.User.Password()
			withCredentials := http.Request{Header: headers}
			withCredentials.SetBasicAuth(target.User.Username(), password)
		}
		target.User = nil
	}

	options := []string{}
	if httpRequest.Method != http.MethodGet {
		options = append(options, "  method: "+quoteJavaScript(httpRequest.Method)+",\n")
	}
	if len(headers) > 0 {
		options = append(options, "  headers: "+formatFetchHeaders(headers)+",\n")
	}
	if withCookies {
		options = append(options, "  credentials: 'include',\n")
	}
	if body != "" {
		options = append(options, "  body: "+quoteJavaScriptText(body)+",\n")
	}

	call := "fetch(" + quoteJavaScript(target.String())
	if len(options) > 0 {
		call += ", {\n" + strings.Join(options, "") + "}"
	}
	return call + ")", nil
}

// formatFetchHeaders writes an object, or a list of pairs when a header is
// repeated, which an object cannot hold.
func formatFetchHeaders(headers http.Header) string {
	names := make([]string, 0, len(headers))
	isRepeated := false
	for name, values := range headers {
		names = append(names, name)
		isRepeated = isRepeated || len(values) > 1
	}
	sort.Strings(names)

	open, separator, end, closing := "{\n", ": ", ",\n", "  }"
	if isRepeated {
		open, separator, end, closing = "[\n", ", ", "],\n", "  ]"
	}
	var builder strings.Builder
	builder.WriteString(open)
	for _, name := range names {
		for _, value := range headers[name] {
			builder.WriteString("    ")
			if isRepeated {
				builder.WriteString("[")
			}
			builder.WriteString(quoteJavaScript(name) + separator + quoteJavaScript(value) + end)
		}
	}
	builder.WriteString(closing)
	return builder.String()
}

// quoteJavaScript writes value as a string between single quotes.
func quoteJavaScript(value string) string {
	return "'" + escapeJavaScript(value, '\'') + "'"
}

// quoteJavaScriptText keeps the lines of a text, such as indented JSON, in a
// template literal.
func quoteJavaScriptText(value string) string {
	if !strings.Contains(value, "\n") {
		return quoteJavaScript(value)
	}
	return "`" + escapeJavaScript(value, '`') + "`"
}

func escapeJavaScript(value string, quote rune) string {
	var builder strings.Builder
	for index, character := range value {
		switch {
		case character == '\\' || character == quote:
			builder.WriteRune('\\')
			builder.WriteRune(character)
		case quote == '`' && character == '$' && strings.HasPrefix(value[index:], "${"):
			builder.WriteString(`\$`)
		case character == '\n' && quote == '`', character == '\t':
			builder.WriteRune(character)
		case character < ' ' || character == '\u2028' || character == '\u2029':
			fmt.Fprintf(&builder, `\u%04x`, character)
		default:
			builder.WriteRune(character)
		}
	}
	return builder.String()
}
