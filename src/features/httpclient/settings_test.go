package httpclient

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/awake-client/awake/src/domain"
)

func TestSettingsDefaultToVerifiedCertificatesAndSixtySeconds(t *testing.T) {
	store := settingsStore{path: filepath.Join(t.TempDir(), "http.yaml")}

	settings := store.read()
	if settings.TimeoutSeconds != 60 || !settings.VerifyCertificates {
		t.Fatalf("unexpected defaults: %+v", settings)
	}
}

func TestSettingsAreSavedAndReadBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "awake", "http.yaml")
	service := newTestService(t, fakeSource{})
	service.settingsStore = settingsStore{path: path}

	if err := service.SetSettings(Settings{TimeoutSeconds: 5, VerifyCertificates: false}); err != nil {
		t.Fatalf("set settings: %v", err)
	}

	read := settingsStore{path: path}.read()
	if read.TimeoutSeconds != 5 || read.VerifyCertificates {
		t.Fatalf("settings not saved: %+v", read)
	}
	if service.Settings() != read {
		t.Fatalf("settings not applied: %+v", service.Settings())
	}
}

func TestSettingsRefuseATimeoutOutOfRange(t *testing.T) {
	service := newTestService(t, fakeSource{})

	for _, seconds := range []int{0, -1, MaximumTimeoutSeconds + 1} {
		err := service.SetSettings(Settings{TimeoutSeconds: seconds, VerifyCertificates: true})
		if !errors.Is(err, ErrInvalidTimeout) {
			t.Errorf("timeout %d: expected ErrInvalidTimeout, got %v", seconds, err)
		}
	}
	if service.Settings() != DefaultSettings() {
		t.Fatalf("refused settings were applied: %+v", service.Settings())
	}
}

func TestCertificateVerificationCanBeTurnedOff(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	service := newTestService(t, fakeSource{request: domain.Request{Method: domain.MethodGet, URL: server.URL}})

	// The test server's certificate is self-signed: refused by default, with
	// a pointer to the setting.
	_, err := service.Send("", "request.yaml", "")
	if err == nil || !strings.Contains(err.Error(), "turn off certificate verification") {
		t.Fatalf("expected a certificate error pointing to Settings, got %v", err)
	}

	if err := service.SetSettings(Settings{TimeoutSeconds: 60, VerifyCertificates: false}); err != nil {
		t.Fatalf("set settings: %v", err)
	}
	response, err := service.Send("", "request.yaml", "")
	if err != nil {
		t.Fatalf("send without certificate checks: %v", err)
	}
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("unexpected status: %d", response.StatusCode)
	}
}

func TestTimeoutSettingBoundsTheExchange(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		<-release
		writer.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	defer close(release)

	service := newTestService(t, fakeSource{request: domain.Request{Method: domain.MethodGet, URL: server.URL}})
	if err := service.SetSettings(Settings{TimeoutSeconds: 1, VerifyCertificates: true}); err != nil {
		t.Fatalf("set settings: %v", err)
	}

	startedAt := time.Now()
	if _, err := service.Send("", "request.yaml", ""); err == nil {
		t.Fatal("expected the exchange to time out")
	}
	if elapsed := time.Since(startedAt); elapsed > 5*time.Second {
		t.Fatalf("the timeout did not apply: %s", elapsed)
	}
}
