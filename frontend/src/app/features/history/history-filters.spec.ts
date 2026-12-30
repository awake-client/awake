import { Origin } from '@bindings/github.com/awake-client/awake/src/features/history/models';
import {
  HistoryFiltersStore,
  NO_FILTERS,
  folderOptions,
  hasFilters,
  statusOptions,
  toHistoryFilter,
} from './history-filters';

const NOW = new Date(2027, 0, 1, 15, 30);

describe('history filters', () => {
  it('turns periods into local days', () => {
    const today = toHistoryFilter({ ...NO_FILTERS, period: 'today' }, NOW);
    expect(today.From).toBe(new Date(2027, 0, 1).toISOString());
    expect(today.To).toBe('');
    const week = toHistoryFilter({ ...NO_FILTERS, period: 'week' }, NOW);
    expect(week.From).toBe(new Date(2026, 11, 26).toISOString());
  });

  it('includes the last day of a custom period', () => {
    const filter = toHistoryFilter(
      { ...NO_FILTERS, period: 'custom', from: '2026-12-30', to: '2026-12-31' },
      NOW,
    );
    expect(filter.From).toBe(new Date(2026, 11, 30).toISOString());
    expect(filter.To).toBe(new Date(2027, 0, 1).toISOString());
  });

  it('tells whether anything is filtered', () => {
    expect(hasFilters(NO_FILTERS)).toBe(false);
    expect(hasFilters({ ...NO_FILTERS, text: '  ' })).toBe(false);
    expect(hasFilters({ ...NO_FILTERS, period: 'custom' })).toBe(false);
    expect(hasFilters({ ...NO_FILTERS, origin: Origin.OriginAgent })).toBe(true);
  });

  it('offers what the history holds', () => {
    const facets = {
      Methods: ['GET'],
      StatusCodes: [200, 404],
      Folders: ['collections/shop/orders', 'local/notes'],
      Agents: [],
    };
    expect(statusOptions(facets, '').map((option) => option.value)).toEqual([
      ...['', '2xx', '3xx', '4xx', '5xx'],
      ...['200', '404'],
    ]);
    expect(statusOptions(null, '4xx').length).toBe(5);
    expect(folderOptions(facets, '').slice(1)).toEqual([
      { value: 'collections/shop/orders', label: 'shop/orders', hint: undefined },
      { value: 'local/notes', label: 'notes', hint: 'Private' },
    ]);
  });

  it('forgets the filters of another workspace', () => {
    const store = new HistoryFiltersStore();
    store.useWorkspace('/a');
    store.filters.set({ ...NO_FILTERS, method: 'GET' });
    store.useWorkspace('/a');
    expect(store.filters().method).toBe('GET');
    store.useWorkspace('/b');
    expect(store.filters()).toEqual(NO_FILTERS);
  });
});
