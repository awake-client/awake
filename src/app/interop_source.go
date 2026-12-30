package app

import (
	"errors"
	"os"
	"strings"

	"github.com/awake-client/awake/src/domain"
	"github.com/awake-client/awake/src/features/collections"
	"github.com/awake-client/awake/src/features/environments"
	"github.com/awake-client/awake/src/features/interop"
)

// interopAdapter connects the interop feature to collection files. It lives in
// the application layer so interop only depends on its own ports.
type interopAdapter struct{}

func (interopAdapter) CreateCollection(workspaceRoot string, relativePath string, collection domain.Collection) error {
	return collections.NewRepository(workspaceRoot).CreateCollection(relativePath, collection)
}

func (interopAdapter) CreateEnvironment(workspaceRoot string, scope string, fileName string, environment interop.Environment) error {
	repository, err := environments.NewScopedRepository(workspaceRoot, scope)
	if err != nil {
		return err
	}
	if _, err := repository.Load(fileName); err == nil {
		return os.ErrExist
	} else if !errors.Is(err, environments.ErrEnvironmentNotFound) {
		return err
	}
	return repository.Save(fileName, environments.Environment{
		Name:            environment.Name,
		Variables:       environment.Variables,
		SecretVariables: environment.SecretVariables,
	})
}

func (interopAdapter) CreateRequest(workspaceRoot string, relativePath string, request domain.Request) error {
	return collections.NewRepository(workspaceRoot).CreateRequest(relativePath, request)
}

func (interopAdapter) CreateFolder(workspaceRoot string, relativePath string, folder domain.Collection) error {
	repository := collections.NewRepository(workspaceRoot)
	if err := repository.CreateFolder(relativePath, folder.Name); errors.Is(err, collections.ErrEntryExists) {
		return os.ErrExist
	} else if err != nil {
		return err
	}
	return repository.UpdateCollection(relativePath, folder)
}

func (interopAdapter) LoadCollections(workspaceRoot string) ([]interop.CollectionSnapshot, error) {
	repository := collections.NewRepository(workspaceRoot)

	entries, err := repository.List("")
	if err != nil {
		return nil, err
	}

	snapshots := make([]interop.CollectionSnapshot, 0, len(entries))
	for _, entry := range entries {
		if entry.Kind != collections.KindCollection {
			continue
		}

		snapshot := interop.CollectionSnapshot{
			Name:     entry.Name,
			Requests: []interop.RequestSnapshot{},
			Folders:  map[string]domain.Collection{},
		}

		metadata, err := repository.LoadCollection(entry.Path)
		if err != nil && !errors.Is(err, collections.ErrEntryNotFound) {
			return nil, err
		}
		if err == nil {
			snapshot.Name = metadata.Name
			snapshot.Documentation = metadata.Documentation
			snapshot.Variables = metadata.Variables
			snapshot.Headers = metadata.Headers
			snapshot.Authentication = metadata.Authentication
		}

		if err := collectRequests(repository, entry.Path, entry.Path, &snapshot); err != nil {
			return nil, err
		}

		environments, err := loadCollectionEnvironments(workspaceRoot, entry.Path)
		if err != nil {
			return nil, err
		}
		snapshot.Environments = environments

		snapshots = append(snapshots, snapshot)
	}

	return snapshots, nil
}

// loadCollectionEnvironments reads the environments of a collection, merged
// with their local overrides. Secret variables keep their name and lose their
// value, so an export never writes a secret.
func loadCollectionEnvironments(workspaceRoot string, scope string) ([]interop.Environment, error) {
	repository, err := environments.NewScopedRepository(workspaceRoot, scope)
	if err != nil {
		return nil, err
	}

	summaries, err := repository.List()
	if err != nil {
		return nil, err
	}

	loaded := make([]interop.Environment, 0, len(summaries))
	for _, summary := range summaries {
		resolved, err := repository.Load(summary.FileName)
		if err != nil {
			return nil, err
		}

		variables := map[string]string{}
		for _, layer := range resolved.Layers() {
			for name, value := range layer {
				variables[name] = value
			}
		}

		secrets := resolved.SecretNames()
		for _, name := range secrets {
			delete(variables, name)
		}

		loaded = append(loaded, interop.Environment{
			Name:            resolved.Name,
			Variables:       variables,
			SecretVariables: secrets,
		})
	}

	return loaded, nil
}

func collectRequests(
	repository *collections.Repository,
	collectionPath string,
	directoryPath string,
	snapshot *interop.CollectionSnapshot,
) error {
	entries, err := repository.List(directoryPath)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		if entry.Kind == collections.KindRequest {
			request, err := repository.LoadRequest(entry.Path)
			if err != nil {
				return err
			}

			snapshot.Requests = append(snapshot.Requests, interop.RequestSnapshot{
				RelativePath: strings.TrimPrefix(entry.Path, collectionPath+"/"),
				Request:      request,
			})
			continue
		}

		folder, err := repository.LoadCollection(entry.Path)
		switch {
		case err == nil:
			snapshot.Folders[strings.TrimPrefix(entry.Path, collectionPath+"/")] = folder
		case !errors.Is(err, domain.ErrInvalidCollection):
			return err
		}
		// An unreadable folder.yaml does not prevent exporting the requests.
		if err := collectRequests(repository, collectionPath, entry.Path, snapshot); err != nil {
			return err
		}
	}

	return nil
}
