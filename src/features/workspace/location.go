package workspace

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
)

// SuggestLocation proposes a folder for a new workspace named name: a
// folder of Documents/Awake, or of Awake in the home folder when there is no
// Documents folder. The folder is free: it does not exist or is empty.
func (service *Service) SuggestLocation(name string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("workspace: locate the home folder: %w", err)
	}
	return suggestLocation(home, name), nil
}

func suggestLocation(home string, name string) string {
	parent := filepath.Join(home, "Awake")
	if info, err := os.Stat(filepath.Join(home, "Documents")); err == nil && info.IsDir() {
		parent = filepath.Join(home, "Documents", "Awake")
	}

	base := folderName(name)
	for attempt := 1; ; attempt++ {
		candidate := filepath.Join(parent, base)
		if attempt > 1 {
			candidate += "-" + strconv.Itoa(attempt)
		}
		if isFreeFolder(candidate) {
			return candidate
		}
	}
}

// folderName turns a workspace name into a folder name that every system
// accepts.
func folderName(name string) string {
	var builder strings.Builder
	lastWasSeparator := true
	for _, character := range strings.ToLower(name) {
		if unicode.IsLetter(character) || unicode.IsDigit(character) {
			builder.WriteRune(character)
			lastWasSeparator = false
		} else if !lastWasSeparator {
			builder.WriteByte('-')
			lastWasSeparator = true
		}
	}
	if folder := strings.Trim(builder.String(), "-"); folder != "" {
		return folder
	}
	return "workspace"
}

func isFreeFolder(path string) bool {
	entries, err := os.ReadDir(path)
	if errors.Is(err, os.ErrNotExist) {
		return true
	}
	return err == nil && len(entries) == 0
}

// OpenOrCreate opens the workspace in rootPath, or creates one there when the
// folder has none, as in a repository cloned before it held a workspace.
func (service *Service) OpenOrCreate(rootPath string, options CreateOptions) (Configuration, error) {
	configuration, err := service.Open(rootPath)
	if errors.Is(err, ErrWorkspaceNotFound) {
		return service.Create(rootPath, options)
	}
	return configuration, err
}
