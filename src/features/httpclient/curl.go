package httpclient

import (
	"net/http"
	"sort"
	"strings"
)

const curlLineSeparator = " \\\n  "

func formatCurl(httpRequest *http.Request) (string, error) {
	body, err := readRequestBody(httpRequest)
	if err != nil {
		return "", err
	}

	parts := []string{"curl"}
	if httpRequest.Method != http.MethodGet || body != "" {
		parts[0] += " -X " + httpRequest.Method
	}
	parts[0] += " " + quoteShell(httpRequest.URL.String())

	names := make([]string, 0, len(httpRequest.Header))
	for name := range httpRequest.Header {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		for _, value := range httpRequest.Header[name] {
			parts = append(parts, "-H "+quoteShell(name+": "+value))
		}
	}

	if body != "" {
		parts = append(parts, "--data-raw "+quoteShell(body))
	}

	return strings.Join(parts, curlLineSeparator), nil
}

// quoteShell wraps value in single quotes for a POSIX shell, where nothing is
// special inside them except the single quote itself.
func quoteShell(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}
