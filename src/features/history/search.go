package history

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/awake-client/awake/src/domain"
)

// ErrInvalidFilter is returned for a filter that cannot be read.
var ErrInvalidFilter = errors.New("history: invalid filter")

// Origin tells where a request was sent from.
type Origin string

const (
	// OriginApplication keeps the requests sent from the interface.
	OriginApplication Origin = "application"
	// OriginAgent keeps the requests sent by agents through the MCP server.
	OriginAgent Origin = "agent"
)

// Filter narrows the history. Entries must match every field that is set.
type Filter struct {
	// Text must appear in the name, the path or the URL, whatever the case.
	Text   string
	Method string
	// Folder is a collection or a folder, with everything inside it.
	Folder string
	// Status is a code such as 404, or a class such as 4xx.
	Status string
	// From and To bound the execution date, in RFC 3339. To is excluded.
	From   string
	To     string
	Origin Origin
}

// Facets lists the values the history of a workspace can be filtered by.
type Facets struct {
	Methods     []string
	StatusCodes []int
	// Folders holds the paths of the collections and folders.
	Folders []string
	Agents  []string
}

// Search returns the entries that match a filter, newest first. Pass a zero
// beforeID for the first page and the last seen identifier for the next one.
func (service *Service) Search(workspaceRoot string, filter Filter, limit int, beforeID int64) ([]domain.HistoryEntry, error) {
	conditions, arguments, err := filter.conditions()
	if err != nil {
		return nil, err
	}
	return service.list(workspaceRoot, conditions, arguments, limit, beforeID)
}

// Facets returns what the recorded entries can be filtered by.
func (service *Service) Facets(workspaceRoot string) (Facets, error) {
	database, err := service.databaseFor(workspaceRoot)
	if err != nil {
		return Facets{}, err
	}

	methods, err := distinct[string](database, `SELECT DISTINCT method FROM history ORDER BY method`)
	if err != nil {
		return Facets{}, err
	}
	statusCodes, err := distinct[int](database, `SELECT DISTINCT status_code FROM history ORDER BY status_code`)
	if err != nil {
		return Facets{}, err
	}
	paths, err := distinct[string](database, `SELECT DISTINCT request_path FROM history`)
	if err != nil {
		return Facets{}, err
	}
	agents, err := distinct[string](database, `SELECT DISTINCT agent FROM history WHERE agent <> '' ORDER BY agent`)
	if err != nil {
		return Facets{}, err
	}

	return Facets{Methods: methods, StatusCodes: statusCodes, Folders: foldersOf(paths), Agents: agents}, nil
}

func (filter Filter) conditions() ([]string, []any, error) {
	var conditions []string
	var arguments []any
	add := func(condition string, values ...any) {
		conditions = append(conditions, condition)
		arguments = append(arguments, values...)
	}

	if text := strings.TrimSpace(filter.Text); text != "" {
		add(`(instr(lower(request_name), lower(?)) > 0 OR instr(lower(request_path), lower(?)) > 0 OR instr(lower(url), lower(?)) > 0)`, text, text, text)
	}
	if filter.Method != "" {
		add(`method = ?`, filter.Method)
	}
	if folder := strings.Trim(filter.Folder, "/"); folder != "" {
		// SQLite counts characters, so the length is left to it.
		add(`substr(request_path, 1, length(?)) = ?`, folder+"/", folder+"/")
	}
	if filter.Status != "" {
		first, last, err := statusRange(filter.Status)
		if err != nil {
			return nil, nil, err
		}
		add(`status_code BETWEEN ? AND ?`, first, last)
	}
	for _, bound := range []struct{ condition, value string }{
		{`executed_at >= ?`, filter.From},
		{`executed_at < ?`, filter.To},
	} {
		if bound.value == "" {
			continue
		}
		date, err := time.Parse(time.RFC3339, bound.value)
		if err != nil {
			return nil, nil, fmt.Errorf("%w: date %q", ErrInvalidFilter, bound.value)
		}
		// Dates are recorded in UTC to the second, so they sort as text.
		add(bound.condition, date.UTC().Format(time.RFC3339))
	}
	switch filter.Origin {
	case "":
	case OriginApplication:
		add(`agent = ''`)
	case OriginAgent:
		add(`agent <> ''`)
	default:
		return nil, nil, fmt.Errorf("%w: origin %q", ErrInvalidFilter, filter.Origin)
	}
	return conditions, arguments, nil
}

// statusRange reads a code such as 404, or a class such as 4xx.
func statusRange(status string) (int, int, error) {
	if digit, isClass := strings.CutSuffix(strings.ToLower(status), "xx"); isClass {
		if class, err := strconv.Atoi(digit); err == nil && class >= 1 && class <= 9 {
			return class * 100, class*100 + 99, nil
		}
	} else if code, err := strconv.Atoi(status); err == nil {
		return code, code, nil
	}
	return 0, 0, fmt.Errorf("%w: status %q", ErrInvalidFilter, status)
}

// foldersOf returns every collection and folder above the given requests. The
// first segment only tells shared collections from private ones.
func foldersOf(requestPaths []string) []string {
	seen := map[string]bool{}
	folders := []string{}
	for _, path := range requestPaths {
		segments := strings.Split(path, "/")
		for depth := 2; depth < len(segments); depth++ {
			folder := strings.Join(segments[:depth], "/")
			if !seen[folder] {
				seen[folder] = true
				folders = append(folders, folder)
			}
		}
	}
	slices.Sort(folders)
	return folders
}

func distinct[Value any](database *sql.DB, query string) ([]Value, error) {
	rows, err := database.Query(query)
	if err != nil {
		return nil, fmt.Errorf("query history filters: %w", err)
	}
	defer rows.Close()

	values := []Value{}
	for rows.Next() {
		var value Value
		if err := rows.Scan(&value); err != nil {
			return nil, fmt.Errorf("scan history filters: %w", err)
		}
		values = append(values, value)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate history filters: %w", err)
	}
	return values, nil
}
