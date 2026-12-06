package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// cloneTimeout bounds a clone, longer than other operations: a team
// repository may take a while to download.
const cloneTimeout = 5 * time.Minute

// ErrCloneDestination is returned when the clone destination holds files.
var ErrCloneDestination = errors.New("git: the destination folder is not empty")

// Clone copies the repository at url into directory, which must not exist
// or be empty. Credentials come from the git configuration of the computer,
// as for a clone in a terminal.
func (service *Service) Clone(url string, directory string) error {
	url = strings.TrimSpace(url)
	if url == "" {
		return fmt.Errorf("git: repository URL is required")
	}
	directory = filepath.Clean(directory)

	entries, err := os.ReadDir(directory)
	switch {
	case err == nil && len(entries) > 0:
		return ErrCloneDestination
	case err != nil && !errors.Is(err, os.ErrNotExist):
		return fmt.Errorf("git: inspect %s: %w", directory, err)
	}
	if err := os.MkdirAll(filepath.Dir(directory), 0o755); err != nil {
		return fmt.Errorf("git: create %s: %w", filepath.Dir(directory), err)
	}

	cloneContext, cancel := context.WithTimeout(context.Background(), cloneTimeout)
	defer cancel()

	arguments := append(append([]string{}, disableExternalTransport...), "clone", "--quiet", "--", url, directory)
	_, err = (&Client{workingDirectory: filepath.Dir(directory)}).run(cloneContext, arguments...)
	return err
}
