package history

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/awake-client/awake/src/domain"
)

func recordAll(t *testing.T, service *Service, root string, entries ...domain.HistoryEntry) {
	t.Helper()
	for _, entry := range entries {
		if err := service.Record(root, entry); err != nil {
			t.Fatalf("record history: %v", err)
		}
	}
}

func TestSearchAppliesEveryFilter(t *testing.T) {
	service := NewService()
	root := t.TempDir()
	recordAll(t, service, root,
		domain.HistoryEntry{RequestPath: "collections/été/list.yaml", RequestName: "List", Method: "GET", URL: "https://a.test/users", StatusCode: 200, ExecutedAt: "2026-12-01T10:00:00Z"},
		domain.HistoryEntry{RequestPath: "collections/été/admin/create.yaml", RequestName: "Create", Method: "POST", URL: "https://a.test/users", StatusCode: 404, ExecutedAt: "2026-12-02T10:00:00Z", Agent: "claude-code"},
		domain.HistoryEntry{RequestPath: "collections/été-2/list.yaml", RequestName: "Other", Method: "GET", URL: "https://b.test/100%_done", StatusCode: 500, ExecutedAt: "2026-12-03T10:00:00Z"},
	)

	cases := map[string]struct {
		filter   Filter
		expected []string
	}{
		"nothing":          {Filter{}, []string{"Other", "Create", "List"}},
		"text in the name": {Filter{Text: " crea "}, []string{"Create"}},
		"text in the URL":  {Filter{Text: "A.TEST"}, []string{"Create", "List"}},
		"text is literal":  {Filter{Text: "%_"}, []string{"Other"}},
		"method":           {Filter{Method: "GET"}, []string{"Other", "List"}},
		"folder":           {Filter{Folder: "collections/été"}, []string{"Create", "List"}},
		"nested folder":    {Filter{Folder: "collections/été/admin"}, []string{"Create"}},
		"status":           {Filter{Status: "200"}, []string{"List"}},
		"status class":     {Filter{Status: "4xx"}, []string{"Create"}},
		"from, included":   {Filter{From: "2026-12-02T10:00:00.000Z"}, []string{"Other", "Create"}},
		"to, excluded":     {Filter{To: "2026-12-02T10:00:00.000Z"}, []string{"List"}},
		"other time zone":  {Filter{From: "2026-12-02T11:30:00+01:00"}, []string{"Other"}},
		"agents":           {Filter{Origin: OriginAgent}, []string{"Create"}},
		"application":      {Filter{Origin: OriginApplication}, []string{"Other", "List"}},
		"together":         {Filter{Method: "GET", Status: "2xx", Origin: OriginApplication}, []string{"List"}},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			entries, err := service.Search(root, test.filter, 0, 0)
			if err != nil {
				t.Fatalf("search: %v", err)
			}
			names := make([]string, 0, len(entries))
			for _, entry := range entries {
				names = append(names, entry.RequestName)
			}
			if !slices.Equal(names, test.expected) {
				t.Errorf("expected %v, got %v", test.expected, names)
			}
		})
	}

	first, err := service.Search(root, Filter{Method: "GET"}, 1, 0)
	if err != nil || len(first) != 1 {
		t.Fatalf("first page: %v, %v", first, err)
	}
	next, err := service.Search(root, Filter{Method: "GET"}, 1, first[0].ID)
	if err != nil || len(next) != 1 || next[0].RequestName != "List" {
		t.Errorf("the next page must keep the filter, got %v, %v", next, err)
	}

	for _, filter := range []Filter{{Status: "abc"}, {Status: "xx"}, {From: "yesterday"}, {Origin: "phone"}} {
		if _, err := service.Search(root, filter, 0, 0); !errors.Is(err, ErrInvalidFilter) {
			t.Errorf("%+v: expected ErrInvalidFilter, got %v", filter, err)
		}
	}
}

func TestFacetsListWhatWasRecorded(t *testing.T) {
	service := NewService()
	root := t.TempDir()
	recordAll(t, service, root,
		domain.HistoryEntry{RequestPath: "collections/shop/orders/list.yaml", Method: "POST", StatusCode: 404, Agent: "codex"},
		domain.HistoryEntry{RequestPath: "local/notes/list.yaml", Method: "GET", StatusCode: 200},
		domain.HistoryEntry{RequestPath: "local/notes/list.yaml", Method: "GET", StatusCode: 200},
	)
	facets, err := service.Facets(root)
	if err != nil {
		t.Fatalf("facets: %v", err)
	}
	if !slices.Equal(facets.Methods, []string{"GET", "POST"}) ||
		!slices.Equal(facets.StatusCodes, []int{200, 404}) ||
		!slices.Equal(facets.Folders, []string{"collections/shop", "collections/shop/orders", "local/notes"}) ||
		!slices.Equal(facets.Agents, []string{"codex"}) {
		t.Errorf("unexpected facets: %+v", facets)
	}
}

func TestHistoryWithoutAgentsIsUpgraded(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, directoryName), 0o755); err != nil {
		t.Fatal(err)
	}
	database, err := sql.Open("sqlite", filepath.Join(root, directoryName, databaseFileName))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`CREATE TABLE history (
	id INTEGER PRIMARY KEY AUTOINCREMENT, request_path TEXT NOT NULL, request_name TEXT NOT NULL,
	method TEXT NOT NULL, url TEXT NOT NULL, status_code INTEGER NOT NULL,
	duration_milliseconds INTEGER NOT NULL, size_bytes INTEGER NOT NULL,
	environment TEXT NOT NULL DEFAULT '', executed_at TEXT NOT NULL);
INSERT INTO history VALUES (1, 'collections/a/old.yaml', 'Old', 'GET', '', 200, 1, 1, '', '2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	database.Close()

	for range 2 {
		service := NewService()
		recordAll(t, service, root, domain.HistoryEntry{RequestName: "New", Agent: "claude-code"})
		entry, err := service.Entry(root, 1)
		if err != nil || entry.RequestName != "Old" || entry.Agent != "" {
			t.Fatalf("unexpected old entry: %+v, %v", entry, err)
		}
		entries, err := service.List(root, 1, 0)
		if err != nil || entries[0].Agent != "claude-code" {
			t.Fatalf("unexpected new entry: %+v, %v", entries, err)
		}
	}
}
