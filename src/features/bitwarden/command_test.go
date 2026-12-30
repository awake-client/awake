package bitwarden

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// installFakeCommand puts a shell script named bw in the PATH.
func installFakeCommand(t *testing.T, script string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake command is a shell script")
	}
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, binaryName), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", directory+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestRunReturnsTheResponseOfAFailedCommand(t *testing.T) {
	installFakeCommand(t, `echo noise >&2; echo "{\"session\":\"$BW_SESSION\"}"; exit 1`)
	t.Setenv(sessionVariable, "from-the-terminal")

	output, err := systemRunner{}.run(context.Background(), map[string]string{sessionVariable: "mine"}, "get")
	if err != nil || strings.TrimSpace(output) != `{"session":"mine"}` {
		t.Errorf("unexpected output %q, %v", output, err)
	}
}

func TestRunStopsAtAPasswordPrompt(t *testing.T) {
	installFakeCommand(t, `printf '? Master pass' >&2; printf 'word: [input is hidden]' >&2; exec sleep 20`)

	startedAt := time.Now()
	if _, err := (systemRunner{}).run(context.Background(), nil, "unlock"); err == nil {
		t.Error("expected a failure")
	}
	if elapsed := time.Since(startedAt); elapsed > 10*time.Second {
		t.Errorf("expected bw to be stopped at once, it took %s", elapsed)
	}
}

func TestRunReportsATimeout(t *testing.T) {
	installFakeCommand(t, `exec sleep 20`)
	operationContext, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	if _, err := (systemRunner{}).run(operationContext, nil, "sync"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("expected a timeout, got %v", err)
	}
}

func TestCommandEnvironmentFindsNodeBesideTheCommand(t *testing.T) {
	binary := filepath.Join("tools", "node", "bin", binaryName)
	environment := commandEnvironment([]string{"HOME=/home/ada", "Path=/usr/bin", "BW_SESSION=old"}, binary, map[string]string{noInteraction: "true"})

	expected := []string{"HOME=/home/ada", "PATH=" + filepath.Dir(binary) + string(os.PathListSeparator) + "/usr/bin", "BW_NOINTERACTION=true"}
	if !slices.Equal(environment, expected) {
		t.Errorf("unexpected environment %v", environment)
	}
}

func TestRunTellsWhichVersionOfTheAppIsNeeded(t *testing.T) {
	installFakeCommand(t, `printf 'Error: Biometric unlock requires Bitwarden Desktop 2026.9.0 or newer. Timed out\n' >&2; echo '? Master password: ' >&2; exec sleep 20`)

	_, err := systemRunner{}.run(context.Background(), nil, "unlock")
	var unreachable appUnreachableError
	if !errors.As(err, &unreachable) || unreachable.minimumVersion != "2026.9.0" {
		t.Errorf("expected the version, got %v", err)
	}
}
