package bitwarden

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/awake-client/awake/src/shared/process"
)

const (
	binaryName         = "bw"
	sessionVariable    = "BW_SESSION"
	passwordVariable   = "AWAKE_BW_PASSWORD"
	noInteraction      = "BW_NOINTERACTION"
	passwordPromptText = "Master password"

	outputWaitDelay = 2 * time.Second
)

// commandRunner runs bw with variables added to the environment, never in the
// arguments, which other programs can list. It returns the standard output,
// where --response writes a JSON document whether bw succeeds or fails.
type commandRunner interface {
	isInstalled() bool
	run(operationContext context.Context, environment map[string]string, arguments ...string) (string, error)
}

type systemRunner struct{}

func (systemRunner) isInstalled() bool {
	_, err := findBinary()
	return err == nil
}

func (systemRunner) run(operationContext context.Context, environment map[string]string, arguments ...string) (string, error) {
	binary, err := findBinary()
	if err != nil {
		return "", err
	}
	commandContext, cancel := context.WithCancel(operationContext)
	defer cancel()

	command := exec.CommandContext(commandContext, binary, arguments...)
	command.Env = commandEnvironment(os.Environ(), binary, environment)
	// On Windows bw.cmd starts node, which outlives it when it is stopped and
	// keeps the output open.
	command.WaitDelay = outputWaitDelay
	process.HideConsoleWindow(command)
	var output bytes.Buffer
	command.Stdout = &output
	// Without a terminal nobody can answer a prompt: bw is stopped there.
	command.Stderr = &promptWatcher{onPrompt: cancel}
	err = command.Run()
	if operationContext.Err() != nil {
		return "", operationContext.Err()
	}
	if output.Len() > 0 {
		// A failure is described in the response.
		return output.String(), nil
	}
	return "", err
}

// commandEnvironment adds variables to the environment of Awake. The folder of
// bw joins the PATH, since npm installs a script run by the node beside it.
func commandEnvironment(inherited []string, binary string, added map[string]string) []string {
	result := []string{}
	path := filepath.Dir(binary)
	for _, entry := range inherited {
		name, value, _ := strings.Cut(entry, "=")
		if strings.EqualFold(name, "PATH") {
			path += string(os.PathListSeparator) + value
			continue
		}
		if name == sessionVariable || name == noInteraction {
			continue
		}
		result = append(result, entry)
	}
	result = append(result, "PATH="+path)
	for name, value := range added {
		result = append(result, name+"="+value)
	}
	return result
}

// promptWatcher calls onPrompt when bw asks for the master password.
type promptWatcher struct {
	seen     string
	onPrompt func()
}

func (watcher *promptWatcher) Write(content []byte) (int, error) {
	watcher.seen += string(content)
	if strings.Contains(watcher.seen, passwordPromptText) {
		watcher.onPrompt()
	}
	// Enough to find a prompt split between two writes.
	if extra := len(watcher.seen) - len(passwordPromptText); extra > 0 {
		watcher.seen = watcher.seen[extra:]
	}
	return len(content), nil
}

// findBinary looks for bw in the PATH, then where installers put it: a
// graphical application does not always inherit the PATH of the shell.
func findBinary() (string, error) {
	if binary, err := exec.LookPath(binaryName); err == nil {
		return binary, nil
	}
	for _, candidate := range binaryCandidates() {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, nil
		}
	}
	return "", ErrNotInstalled
}

func binaryCandidates() []string {
	home, _ := os.UserHomeDir()
	if runtime.GOOS == "windows" {
		return []string{
			filepath.Join(os.Getenv("APPDATA"), "npm", binaryName+".cmd"),
			filepath.Join(os.Getenv("ProgramFiles"), "nodejs", binaryName+".cmd"),
			filepath.Join(os.Getenv("ProgramData"), "chocolatey", "bin", binaryName+".exe"),
			filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "WinGet", "Links", binaryName+".exe"),
			filepath.Join(home, "scoop", "shims", binaryName+".exe"),
		}
	}
	candidates := []string{
		"/opt/homebrew/bin/" + binaryName,
		"/usr/local/bin/" + binaryName,
		"/snap/bin/" + binaryName,
		filepath.Join(home, ".local", "bin", binaryName),
		filepath.Join(home, ".npm-global", "bin", binaryName),
		filepath.Join(home, ".volta", "bin", binaryName),
	}
	// nvm keeps one folder per version of node; the last is usually the newest.
	versions, _ := filepath.Glob(filepath.Join(home, ".nvm", "versions", "node", "*", "bin", binaryName))
	slices.Reverse(versions)
	return append(candidates, versions...)
}
