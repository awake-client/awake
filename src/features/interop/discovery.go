package interop

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

// DetectedApplications tells which other API clients are installed on this
// computer, so a first launch can offer to bring their collections over.
type DetectedApplications struct {
	Bruno   DetectedApplication
	Postman DetectedApplication
}

// DetectedApplication is an API client found on this computer.
type DetectedApplication struct {
	Installed bool
	// Collections lists the collections found on disk. Postman keeps its
	// collections in its cloud, so its list stays empty.
	Collections []DetectedCollection
}

// DetectedCollection is a collection of another client, ready to import.
type DetectedCollection struct {
	Name string
	Path string
}

// discoveryLocations are the directories detection looks into. Tests point
// them to temporary directories.
type discoveryLocations struct {
	// configuration is the user configuration directory, where Electron
	// applications keep their data.
	configuration string
	// applications are the places where an application may be installed,
	// by application name.
	applications map[string][]string
}

func defaultDiscoveryLocations() discoveryLocations {
	configuration, _ := os.UserConfigDir()
	home, _ := os.UserHomeDir()
	locations := discoveryLocations{configuration: configuration, applications: map[string][]string{}}

	switch runtime.GOOS {
	case "darwin":
		for _, name := range []string{"Bruno", "Postman"} {
			locations.applications[name] = []string{
				filepath.Join("/Applications", name+".app"),
				filepath.Join(home, "Applications", name+".app"),
			}
		}
	case "windows":
		localData := os.Getenv("LOCALAPPDATA")
		programs := os.Getenv("ProgramFiles")
		locations.applications["Bruno"] = []string{
			filepath.Join(localData, "Programs", "bruno"),
			filepath.Join(programs, "Bruno"),
		}
		locations.applications["Postman"] = []string{filepath.Join(localData, "Postman")}
	default:
		locations.applications["Bruno"] = []string{
			"/opt/Bruno", "/usr/bin/bruno", "/snap/bin/bruno",
			"/var/lib/flatpak/app/com.usebruno.Bruno",
			filepath.Join(home, ".local/share/flatpak/app/com.usebruno.Bruno"),
		}
		locations.applications["Postman"] = []string{
			"/opt/Postman", "/usr/bin/postman", "/snap/bin/postman",
			"/var/lib/flatpak/app/com.getpostman.Postman",
			filepath.Join(home, ".local/share/flatpak/app/com.getpostman.Postman"),
		}
	}
	return locations
}

// DetectApplications looks for Bruno and Postman on this computer, and for
// the Bruno collections opened recently. It only reads: nothing is imported.
func (service *Service) DetectApplications() DetectedApplications {
	locations := service.discovery
	if locations.applications == nil {
		locations = defaultDiscoveryLocations()
	}

	brunoData := filepath.Join(locations.configuration, "bruno")
	postmanData := filepath.Join(locations.configuration, "Postman")
	bruno := DetectedApplication{
		Installed:   anyExists(locations.applications["Bruno"]) || directoryExists(brunoData),
		Collections: []DetectedCollection{},
	}
	if locations.configuration != "" {
		bruno.Collections = brunoCollections(brunoData)
	}
	if len(bruno.Collections) > 0 {
		bruno.Installed = true
	}

	return DetectedApplications{
		Bruno: bruno,
		Postman: DetectedApplication{
			Installed:   anyExists(locations.applications["Postman"]) || directoryExists(postmanData),
			Collections: []DetectedCollection{},
		},
	}
}

// brunoPreferences is the part of Bruno's preferences.json that lists what
// was opened.
type brunoPreferences struct {
	LastOpenedCollections []string `json:"lastOpenedCollections"`
	Workspaces            struct {
		LastOpenedWorkspaces []string `json:"lastOpenedWorkspaces"`
	} `json:"workspaces"`
}

// brunoWorkspace is the part of a Bruno workspace.yml that lists its
// collections. A relative path is relative to the workspace directory.
type brunoWorkspace struct {
	Collections []struct {
		Name string `yaml:"name"`
		Path string `yaml:"path"`
	} `yaml:"collections"`
}

// brunoCollections lists the collections Bruno knows, from its preferences
// and from its workspaces, keeping the ones still on disk.
func brunoCollections(dataDirectory string) []DetectedCollection {
	found := map[string]DetectedCollection{}
	add := func(name string, path string) {
		path = filepath.Clean(path)
		if _, known := found[path]; known || !directoryExists(path) || !isBrunoCollectionRoot(path) {
			return
		}
		found[path] = DetectedCollection{Name: brunoCollectionName(name, path), Path: path}
	}

	var preferences brunoPreferences
	if content, err := os.ReadFile(filepath.Join(dataDirectory, "preferences.json")); err == nil {
		_ = json.Unmarshal(content, &preferences)
	}

	workspaces := append([]string{filepath.Join(dataDirectory, "default-workspace")}, preferences.Workspaces.LastOpenedWorkspaces...)
	for _, workspaceDirectory := range workspaces {
		content, err := os.ReadFile(filepath.Join(workspaceDirectory, "workspace.yml"))
		if err != nil {
			continue
		}
		var workspace brunoWorkspace
		if yaml.Unmarshal(content, &workspace) != nil {
			continue
		}
		for _, collection := range workspace.Collections {
			if collection.Path == "" {
				continue
			}
			path := collection.Path
			if !filepath.IsAbs(path) {
				path = filepath.Join(workspaceDirectory, path)
			}
			add(collection.Name, path)
		}
	}
	for _, path := range preferences.LastOpenedCollections {
		if filepath.IsAbs(path) {
			add("", path)
		}
	}

	collections := make([]DetectedCollection, 0, len(found))
	for _, collection := range found {
		collections = append(collections, collection)
	}
	sort.Slice(collections, func(left, right int) bool {
		leftName, rightName := strings.ToLower(collections[left].Name), strings.ToLower(collections[right].Name)
		if leftName != rightName {
			return leftName < rightName
		}
		return collections[left].Path < collections[right].Path
	})
	return collections
}

// brunoCollectionName prefers the name Bruno shows, then the one of
// bruno.json, then the directory name.
func brunoCollectionName(name string, path string) string {
	if strings.TrimSpace(name) != "" {
		return strings.TrimSpace(name)
	}
	if manifest, err := readBrunoManifest(path); err == nil && strings.TrimSpace(manifest.Name) != "" {
		return strings.TrimSpace(manifest.Name)
	}
	return filepath.Base(path)
}

func anyExists(paths []string) bool {
	for _, path := range paths {
		if path == "" {
			continue
		}
		if _, err := os.Stat(path); err == nil {
			return true
		}
	}
	return false
}

func directoryExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
