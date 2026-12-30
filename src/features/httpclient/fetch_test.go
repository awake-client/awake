package httpclient

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os/exec"
	"strings"
	"testing"

	"github.com/awake-client/awake/src/domain"
)

func TestCopyAsJavaScript(t *testing.T) {
	source := fakeSource{
		request: domain.Request{
			Method:         "POST",
			URL:            "{{baseUrl}}/users",
			Headers:        []domain.Header{{Name: "Cookie", Value: "session=1", Enabled: true}},
			Body:           &domain.Body{Type: domain.BodyJSON, Content: "{\n  \"name\": \"O'Brien\"\n}"},
			Authentication: &domain.Authentication{Type: domain.AuthenticationBearer, Token: "{{token}}"},
		},
		layers: []map[string]string{{"baseUrl": "https://api.example.com", "token": "secret"}},
	}
	tests := []struct {
		format   CopyFormat
		expected string
	}{
		{CopyFormatFetch, `fetch('https://api.example.com/users', {
  method: 'POST',
  headers: {
    'Authorization': 'Bearer secret',
    'Content-Type': 'application/json',
  },
  credentials: 'include',
  body: ` + "`{\n  \"name\": \"O'Brien\"\n}`" + `,
});`},
		{CopyFormatNode, `const response = await fetch('https://api.example.com/users', {
  method: 'POST',
  headers: {
    'Authorization': 'Bearer secret',
    'Content-Type': 'application/json',
    'Cookie': 'session=1',
    'User-Agent': 'Awake',
  },
  body: ` + "`{\n  \"name\": \"O'Brien\"\n}`" + `,
});

console.log(response.status, response.statusText);
console.log(await response.text());
`},
	}
	for _, test := range tests {
		t.Run(string(test.format), func(t *testing.T) {
			text, err := newServiceWithStore(source, nil, nil).CopyAs("", "users.yaml", "", test.format, true)
			if err != nil {
				t.Fatalf("CopyAs returned an error: %v", err)
			}
			if text != test.expected {
				t.Errorf("unexpected text:\n%s\nwant:\n%s", text, test.expected)
			}
		})
	}
}

func TestCopyAsRefusesAnUnknownFormat(t *testing.T) {
	service := newServiceWithStore(fakeSource{request: domain.Request{Method: "GET", URL: "https://example.com"}}, nil, nil)
	if _, err := service.CopyAs("", "users.yaml", "", "other", true); err == nil {
		t.Error("expected an error")
	}
}

func TestFormatNodeLimits(t *testing.T) {
	withBody := func(method string, body string) *http.Request {
		request, err := http.NewRequest(method, "https://example.com", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		return request
	}
	if _, err := formatNode(withBody("GET", "text")); !errors.Is(err, errFetchBody) {
		t.Errorf("expected the body of a GET to be refused, got %v", err)
	}
	if _, err := formatNode(withBody("POST", "\xff")); !errors.Is(err, errFetchText) {
		t.Errorf("expected a binary body to be refused, got %v", err)
	}
}

func TestFormatFetchMovesTheCredentialsOfTheURL(t *testing.T) {
	target, _ := url.Parse("https://ada:secret@example.com/")
	text, err := formatFetch(&http.Request{Method: "GET", URL: target, Header: http.Header{"X-Tag": {"a", "b"}}})
	if err != nil {
		t.Fatal(err)
	}
	expected := `fetch('https://example.com/', {
  headers: [
    ['Authorization', 'Basic YWRhOnNlY3JldA=='],
    ['X-Tag', 'a'],
    ['X-Tag', 'b'],
  ],
});`
	if text != expected {
		t.Errorf("unexpected text:\n%s\nwant:\n%s", text, expected)
	}
}

// Node.js reads the literals back, when it is installed.
func TestQuoteJavaScriptKeepsTheText(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	values := []string{
		`O'Brien \n "quoted"`,
		"line\r\nnext `code` ${value} \\${value} $5 \\",
		"tab\t null\x00 é 🎉 \u2028",
	}
	literals := make([]string, len(values))
	for index, value := range values {
		literals[index] = quoteJavaScriptText(value)
	}
	output, err := exec.Command(node, "-e", "console.log(JSON.stringify(["+strings.Join(literals, ",")+"]))").Output()
	if err != nil {
		t.Fatalf("run node: %v", err)
	}
	var read []string
	if err := json.Unmarshal(output, &read); err != nil {
		t.Fatal(err)
	}
	for index, value := range values {
		if read[index] != value {
			t.Errorf("expected %q, got %q", value, read[index])
		}
	}
}

func TestNodeScriptSendsTheRequest(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	content := "{\n  \"name\": \"O'Brien ${x}\"\n}"
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		if request.Method != http.MethodPatch || string(body) != content ||
			request.Header.Get("Cookie") != "session=1" || request.Header.Get("User-Agent") != "Awake" {
			t.Errorf("unexpected request: %s %v %q", request.Method, request.Header, body)
		}
		_, _ = io.WriteString(writer, "received")
	}))
	defer server.Close()

	request, err := http.NewRequest(http.MethodPatch, server.URL, strings.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Cookie", "session=1")
	request.Header.Set("User-Agent", "Awake")
	script, err := formatNode(request)
	if err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(node, "--input-type=module", "-e", script).CombinedOutput()
	if err != nil {
		t.Fatalf("run the script: %v\n%s", err, output)
	}
	if string(output) != "200 OK\nreceived\n" {
		t.Errorf("unexpected output %q", output)
	}
}
