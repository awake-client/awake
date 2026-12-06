package httpclient

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/awake-client/awake/src/shared/files"
	"go.yaml.in/yaml/v3"
)

const (
	// MinimumTimeoutSeconds and MaximumTimeoutSeconds bound the timeout a
	// person may choose for an exchange.
	MinimumTimeoutSeconds = 1
	MaximumTimeoutSeconds = 3600

	settingsFileName = "http.yaml"
)

// ErrInvalidTimeout is returned for a timeout outside the allowed range.
var ErrInvalidTimeout = fmt.Errorf(
	"httpclient: the timeout must be between %d and %d seconds",
	MinimumTimeoutSeconds, MaximumTimeoutSeconds,
)

// Settings adjust how requests are sent on this computer. They are personal,
// not shared through git: they live in the user configuration directory.
type Settings struct {
	// TimeoutSeconds bounds one exchange, from sending the request to reading
	// the whole response.
	TimeoutSeconds int
	// VerifyCertificates checks the TLS certificate of the server. Turning it
	// off accepts self-signed and expired certificates, for local and test
	// servers.
	VerifyCertificates bool
}

// DefaultSettings returns the settings used until a person changes them.
func DefaultSettings() Settings {
	return Settings{
		TimeoutSeconds:     int(DefaultTimeout / time.Second),
		VerifyCertificates: true,
	}
}

func (settings Settings) timeout() time.Duration {
	return time.Duration(settings.TimeoutSeconds) * time.Second
}

func (settings Settings) validate() error {
	if settings.TimeoutSeconds < MinimumTimeoutSeconds || settings.TimeoutSeconds > MaximumTimeoutSeconds {
		return ErrInvalidTimeout
	}
	return nil
}

// storedSettings is the file format. Certificate checks are stored as a skip
// flag so a missing key keeps them on.
type storedSettings struct {
	TimeoutSeconds        int  `yaml:"timeoutSeconds,omitempty"`
	SkipCertificateChecks bool `yaml:"skipCertificateChecks,omitempty"`
}

// settingsStore reads and writes the settings file. An empty path keeps the
// settings in memory only, as tests do.
type settingsStore struct {
	path string
}

// defaultSettingsPath returns the file the settings use outside tests.
func defaultSettingsPath() (string, error) {
	configurationDirectory, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("httpclient: locate the user configuration directory: %w", err)
	}
	return filepath.Join(configurationDirectory, "awake", settingsFileName), nil
}

// read returns the saved settings, or the defaults when there are none or the
// file cannot be used: a broken file must not stop requests from being sent.
func (store settingsStore) read() Settings {
	settings := DefaultSettings()
	if store.path == "" {
		return settings
	}
	content, err := os.ReadFile(store.path)
	if err != nil {
		return settings
	}
	var stored storedSettings
	if err := yaml.Unmarshal(content, &stored); err != nil {
		return settings
	}
	if stored.TimeoutSeconds != 0 {
		settings.TimeoutSeconds = stored.TimeoutSeconds
	}
	settings.VerifyCertificates = !stored.SkipCertificateChecks
	if settings.validate() != nil {
		settings.TimeoutSeconds = DefaultSettings().TimeoutSeconds
	}
	return settings
}

func (store settingsStore) write(settings Settings) error {
	if store.path == "" {
		return nil
	}
	content, err := yaml.Marshal(storedSettings{
		TimeoutSeconds:        settings.TimeoutSeconds,
		SkipCertificateChecks: !settings.VerifyCertificates,
	})
	if err != nil {
		return fmt.Errorf("httpclient: write settings: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(store.path), 0o755); err != nil {
		return fmt.Errorf("httpclient: write settings: %w", err)
	}
	if err := files.WriteAtomically(store.path, content); err != nil {
		return fmt.Errorf("httpclient: write settings: %w", err)
	}
	return nil
}

// clients holds the HTTP clients built from the settings. They are replaced
// together when the settings change, while exchanges in flight keep the
// clients they started with.
type clients struct {
	mutex    sync.RWMutex
	settings Settings
	exchange *http.Client
	stream   *http.Client
}

func newClients(settings Settings) *clients {
	holder := &clients{}
	holder.apply(settings)
	return holder
}

func (holder *clients) apply(settings Settings) {
	exchangeTransport := http.DefaultTransport.(*http.Transport).Clone()
	streamTransport := http.DefaultTransport.(*http.Transport).Clone()
	streamTransport.ResponseHeaderTimeout = streamHeaderTimeout
	if !settings.VerifyCertificates {
		// The person chose to accept any certificate on this computer, for
		// local and test servers.
		exchangeTransport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec
		streamTransport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}   //nolint:gosec
	}

	holder.mutex.Lock()
	defer holder.mutex.Unlock()
	holder.settings = settings
	holder.exchange = &http.Client{Transport: exchangeTransport, Timeout: settings.timeout()}
	// Streams stay open as long as the person wants: only the wait for the
	// response headers is bounded, by the transport.
	holder.stream = &http.Client{Transport: streamTransport}
}

func (holder *clients) current() (Settings, *http.Client, *http.Client) {
	holder.mutex.RLock()
	defer holder.mutex.RUnlock()
	return holder.settings, holder.exchange, holder.stream
}

// Settings returns how requests are sent on this computer.
func (service *Service) Settings() Settings {
	settings, _, _ := service.clients.current()
	return settings
}

// SetSettings saves how requests are sent on this computer. The next exchange
// uses them; exchanges in flight finish with the previous ones.
func (service *Service) SetSettings(settings Settings) error {
	if err := settings.validate(); err != nil {
		return err
	}
	if err := service.settingsStore.write(settings); err != nil {
		return err
	}
	service.clients.apply(settings)
	return nil
}

// sendError wraps a failed exchange. A certificate the client refused points
// to the setting that accepts it.
func sendError(err error) error {
	var verification *tls.CertificateVerificationError
	if errors.As(err, &verification) {
		return fmt.Errorf("send request: %w (to accept this certificate, turn off certificate verification in Settings)", err)
	}
	return fmt.Errorf("send request: %w", err)
}
