package app

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/awake-client/awake/src/domain"
)

func TestLoadCollectionEnvironmentsMergesLocalOverridesAndHidesSecrets(t *testing.T) {
	workspaceRoot := t.TempDir()
	writeFile(t, filepath.Join(workspaceRoot, "collections", "platform", "environments", "production.yaml"), `
name: Production
variables:
  baseUrl: https://api.example.com
  region: eu
secretVariables:
  - token
`)
	writeFile(t, filepath.Join(workspaceRoot, "collections", "platform", "environments", "production.local.yaml"), `
variables:
  baseUrl: https://staging.example.com
  extra: local
`)

	loaded, err := loadCollectionEnvironments(workspaceRoot, "collections/platform")
	if err != nil {
		t.Fatalf("load environments: %v", err)
	}
	if len(loaded) != 1 {
		t.Fatalf("expected one environment, got %+v", loaded)
	}

	environment := loaded[0]
	if environment.Name != "Production" {
		t.Errorf("unexpected name %q", environment.Name)
	}
	if environment.Variables["baseUrl"] != "https://staging.example.com" ||
		environment.Variables["region"] != "eu" ||
		environment.Variables["extra"] != "local" {
		t.Errorf("unexpected variables: %+v", environment.Variables)
	}
	if _, exposed := environment.Variables["token"]; exposed {
		t.Error("a secret variable kept its value")
	}
	if len(environment.SecretVariables) != 1 || environment.SecretVariables[0] != "token" {
		t.Errorf("unexpected secret variables: %+v", environment.SecretVariables)
	}
}

func TestInteropKeepsFolderSettings(t *testing.T) {
	workspaceRoot := t.TempDir()
	adapter := interopAdapter{}
	folder := domain.Collection{
		Name:           "Orders & co",
		Variables:      map[string]string{"page": "1"},
		Headers:        []domain.Header{{Name: "X-Folder", Value: "1", Enabled: true}},
		Authentication: &domain.Authentication{Type: domain.AuthenticationNone},
		Documentation:  "All orders",
	}
	if err := adapter.CreateCollection(workspaceRoot, "collections/shop", domain.Collection{Name: "Shop", Headers: folder.Headers}); err != nil {
		t.Fatalf("create collection: %v", err)
	}
	if err := adapter.CreateFolder(workspaceRoot, "collections/shop/orders", folder); err != nil {
		t.Fatalf("create folder: %v", err)
	}
	if err := adapter.CreateFolder(workspaceRoot, "collections/shop/orders", domain.Collection{Name: "Other"}); !errors.Is(err, os.ErrExist) {
		t.Fatalf("expected an existing folder to be kept, got %v", err)
	}

	// A folder whose settings are invalid is exported without them.
	writeFile(t, filepath.Join(workspaceRoot, "collections", "shop", "broken", "folder.yaml"), "order: []\n")

	snapshots, err := adapter.LoadCollections(workspaceRoot)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(snapshots) != 1 || len(snapshots[0].Headers) != 1 || !reflect.DeepEqual(snapshots[0].Folders["orders"], folder) {
		t.Errorf("unexpected snapshots: %+v", snapshots)
	}
}
