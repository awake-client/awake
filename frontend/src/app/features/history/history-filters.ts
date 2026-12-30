import { Injectable, signal } from '@angular/core';
import {
  Facets,
  Filter,
  Origin,
} from '@bindings/github.com/awake-client/awake/src/features/history/models';
import { SelectOption } from '@shared/select';
import { STATUS_TEXTS } from '@shared/status-texts';
import { translate } from '@core/translations';

export type Period = '' | 'today' | 'week' | 'month' | 'custom';

/** What the user chose above the list. An empty field does not filter. */
export interface HistoryFilters {
  text: string;
  method: string;
  folder: string;
  status: string;
  period: Period;
  /** First and last days of a custom period, as YYYY-MM-DD, both included. */
  from: string;
  to: string;
  origin: Origin;
}

export const NO_FILTERS: HistoryFilters = {
  text: '',
  method: '',
  folder: '',
  status: '',
  period: '',
  from: '',
  to: '',
  origin: Origin.$zero,
};

/** Keeps the filters while a result is open, until the workspace changes. */
@Injectable({ providedIn: 'root' })
export class HistoryFiltersStore {
  readonly filters = signal<HistoryFilters>(NO_FILTERS);
  private workspaceRoot: string | null = null;

  useWorkspace(workspaceRoot: string | null): void {
    if (workspaceRoot !== this.workspaceRoot) {
      this.workspaceRoot = workspaceRoot;
      this.filters.set(NO_FILTERS);
    }
  }
}

/** Translates the choices into the filter of the history, in local days. */
export function toHistoryFilter(filters: HistoryFilters, now = new Date()): Filter {
  const { from, to } = periodBounds(filters, now);
  return {
    Text: filters.text.trim(),
    Method: filters.method,
    Folder: filters.folder,
    Status: filters.status,
    From: from?.toISOString() ?? '',
    To: to?.toISOString() ?? '',
    Origin: filters.origin,
  };
}

/** Whether the filters hide anything: a custom period without dates does not. */
export function hasFilters(filters: HistoryFilters): boolean {
  return Object.values(toHistoryFilter(filters)).some((value) => value !== '');
}

function periodBounds(filters: HistoryFilters, now: Date): { from?: Date; to?: Date } {
  const startOfDay = (daysAgo: number) =>
    new Date(now.getFullYear(), now.getMonth(), now.getDate() - daysAgo);
  switch (filters.period) {
    case 'today':
      return { from: startOfDay(0) };
    case 'week':
      return { from: startOfDay(6) };
    case 'month':
      return { from: startOfDay(29) };
    case 'custom':
      return { from: localDay(filters.from, 0), to: localDay(filters.to, 1) };
    default:
      return {};
  }
}

/** Midnight of a YYYY-MM-DD day in the local time zone, some days later. */
function localDay(value: string, daysLater: number): Date | undefined {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value);
  return match ? new Date(+match[1], +match[2] - 1, +match[3] + daysLater) : undefined;
}

export function methodOptions(facets: Facets | null, selected: string): SelectOption[] {
  return [
    { value: '', label: translate('All methods') },
    ...withSelected(facets?.Methods ?? [], selected).map((method) => ({
      value: method,
      label: method,
    })),
  ];
}

export function folderOptions(facets: Facets | null, selected: string): SelectOption[] {
  return [
    { value: '', label: translate('All folders') },
    ...withSelected(facets?.Folders ?? [], selected).map((folder) => ({
      value: folder,
      label: folder.slice(folder.indexOf('/') + 1),
      hint: folder.startsWith('local/') ? translate('Private') : undefined,
    })),
  ];
}

export function statusOptions(facets: Facets | null, selected: string): SelectOption[] {
  const classes: SelectOption[] = [
    { value: '', label: translate('All statuses') },
    { value: '2xx', label: '2xx', hint: translate('Success') },
    { value: '3xx', label: '3xx', hint: translate('Redirection') },
    { value: '4xx', label: '4xx', hint: translate('Client error') },
    { value: '5xx', label: '5xx', hint: translate('Server error') },
  ];
  const exact = withSelected(
    (facets?.StatusCodes ?? []).map(String),
    classes.some((option) => option.value === selected) ? '' : selected,
  );
  return [
    ...classes,
    ...exact.map((code) => ({ value: code, label: code, hint: STATUS_TEXTS[Number(code)] })),
  ];
}

export function periodOptions(): SelectOption[] {
  return [
    { value: '', label: translate('Any date') },
    { value: 'today', label: translate('Today') },
    { value: 'week', label: translate('Last 7 days') },
    { value: 'month', label: translate('Last 30 days') },
    { value: 'custom', label: translate('Between two dates…') },
  ];
}

export function originOptions(): SelectOption[] {
  return [
    { value: Origin.$zero, label: translate('Sent by anyone') },
    { value: Origin.OriginApplication, label: translate('Sent from Awake') },
    { value: Origin.OriginAgent, label: translate('Sent by agents') },
  ];
}

/** A chosen value stays in its list after its last entry was deleted. */
function withSelected(values: string[], selected: string): string[] {
  return !selected || values.includes(selected) ? values : [selected, ...values];
}
