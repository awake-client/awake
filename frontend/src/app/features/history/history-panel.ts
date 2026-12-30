import { Component, DestroyRef, computed, inject, signal } from '@angular/core';
import { Router } from '@angular/router';
import * as HistoryService from '@bindings/github.com/awake-client/awake/src/features/history/service';
import { HistoryEntry } from '@bindings/github.com/awake-client/awake/src/domain/models';
import {
  Facets,
  Origin,
} from '@bindings/github.com/awake-client/awake/src/features/history/models';
import { WorkspaceStore } from '@core/workspace-store';
import { AgentBadge } from '@shared/agent-badge';
import { EmptyState } from '@shared/empty-state';
import { Icon } from '@shared/icon';
import { Select } from '@shared/select';
import { Translate } from '@shared/translate';
import { currentLanguage } from '@core/language';
import {
  HistoryFilters,
  HistoryFiltersStore,
  NO_FILTERS,
  Period,
  folderOptions,
  hasFilters,
  methodOptions,
  originOptions,
  periodOptions,
  statusOptions,
  toHistoryFilter,
} from './history-filters';

const PAGE_SIZE = 50;
/** Waits for a pause in the typing before searching. */
const TEXT_DELAY = 200;
/** Agents record their requests from another process, which sends no event. */
const REFRESH_INTERVAL = 5000;

/**
 * Lists the requests executed in this workspace, newest first, whether they
 * were sent from the interface or by an agent. The filters apply to the whole
 * history, not only to the pages already loaded.
 */
@Component({
  selector: 'app-history-panel',
  imports: [AgentBadge, EmptyState, Icon, Select, Translate],
  templateUrl: './history-panel.html',
  styleUrl: './history-panel.css',
})
export class HistoryPanel {
  private readonly workspaceStore = inject(WorkspaceStore);
  private readonly router = inject(Router);
  private readonly filtersStore = inject(HistoryFiltersStore);

  protected readonly entries = signal<HistoryEntry[]>([]);
  protected readonly isLoading = signal(true);
  protected readonly isLoadingMore = signal(false);
  protected readonly isClearing = signal(false);
  protected readonly confirmingClear = signal(false);
  protected readonly hasMore = signal(false);
  protected readonly errorMessage = signal<string | null>(null);

  protected readonly filters = this.filtersStore.filters;
  protected readonly isFiltered = computed(() => hasFilters(this.filters()));
  private readonly facets = signal<Facets | null>(null);
  protected readonly methodOptions = computed(() =>
    methodOptions(this.facets(), this.filters().method),
  );
  protected readonly folderOptions = computed(() =>
    folderOptions(this.facets(), this.filters().folder),
  );
  protected readonly statusOptions = computed(() =>
    statusOptions(this.facets(), this.filters().status),
  );
  protected readonly periodOptions = periodOptions();
  protected readonly originOptions = originOptions();

  /** Counts the searches, so a late answer never replaces a newer one. */
  private search = 0;
  private textTimer: ReturnType<typeof setTimeout> | undefined;

  constructor() {
    this.filtersStore.useWorkspace(this.workspaceStore.rootPath());
    void this.load();

    const refresh = setInterval(() => void this.addLatest(), REFRESH_INTERVAL);
    inject(DestroyRef).onDestroy(() => {
      clearInterval(refresh);
      clearTimeout(this.textTimer);
    });
  }

  protected setFilter(change: Partial<HistoryFilters>): void {
    this.filters.update((filters) => ({ ...filters, ...change }));
    clearTimeout(this.textTimer);
    void this.load();
  }

  protected setText(text: string): void {
    this.filters.update((filters) => ({ ...filters, text }));
    clearTimeout(this.textTimer);
    this.textTimer = setTimeout(() => void this.load(), TEXT_DELAY);
  }

  protected setPeriod(period: string): void {
    this.setFilter({ period: period as Period });
  }

  protected setOrigin(origin: string): void {
    this.setFilter({ origin: origin as Origin });
  }

  protected clearFilters(): void {
    this.setFilter(NO_FILTERS);
  }

  /** Loads the first page. The previous results stay until it arrives. */
  protected async load(): Promise<void> {
    const workspaceRoot = this.workspaceStore.rootPath();
    if (!workspaceRoot) {
      return;
    }

    const search = ++this.search;
    this.errorMessage.set(null);

    try {
      const [entries, facets] = await Promise.all([
        this.page(workspaceRoot, 0),
        HistoryService.Facets(workspaceRoot),
      ]);
      if (search !== this.search) {
        return;
      }
      this.entries.set(entries);
      this.facets.set(facets);
      this.hasMore.set(entries.length === PAGE_SIZE);
    } catch (error) {
      if (search === this.search) {
        this.errorMessage.set(describeError(error));
      }
    } finally {
      if (search === this.search) {
        this.isLoading.set(false);
      }
    }
  }

  protected async loadMore(): Promise<void> {
    const workspaceRoot = this.workspaceStore.rootPath();
    const lastEntry = this.entries().at(-1);
    if (!workspaceRoot || !lastEntry || this.isLoadingMore()) {
      return;
    }

    const search = this.search;
    this.isLoadingMore.set(true);

    try {
      const entries = await this.page(workspaceRoot, lastEntry.ID);
      if (search === this.search) {
        this.entries.update((current) => [...current, ...entries]);
        this.hasMore.set(entries.length === PAGE_SIZE);
      }
    } catch (error) {
      this.errorMessage.set(describeError(error));
    } finally {
      this.isLoadingMore.set(false);
    }
  }

  /** Adds the requests sent since the list was loaded, mostly by agents. */
  private async addLatest(): Promise<void> {
    const workspaceRoot = this.workspaceStore.rootPath();
    if (!workspaceRoot || document.hidden || this.isLoading() || this.isClearing()) {
      return;
    }

    const search = this.search;
    try {
      const latest = await this.page(workspaceRoot, 0);
      const newest = this.entries()[0]?.ID ?? 0;
      const added = latest.filter((entry) => entry.ID > newest);
      if (search !== this.search || added.length === 0) {
        return;
      }
      if (added.length === PAGE_SIZE) {
        // Entries may be missing between this page and the list.
        await this.load();
        return;
      }
      this.entries.update((current) => [...added, ...current]);
      this.facets.set(await HistoryService.Facets(workspaceRoot));
    } catch {
      // The next refresh tries again; the list on screen is still right.
    }
  }

  private async page(workspaceRoot: string, beforeID: number): Promise<HistoryEntry[]> {
    const filter = toHistoryFilter(this.filters());
    return (await HistoryService.Search(workspaceRoot, filter, PAGE_SIZE, beforeID)) ?? [];
  }

  /** Opens the request on this very execution, in its history tab. */
  protected open(entry: HistoryEntry): void {
    void this.router.navigate(['/workspace/request', ...entry.RequestPath.split('/')], {
      state: { execution: entry.ID },
    });
  }

  /** Deletes one execution from the history. */
  protected async remove(entry: HistoryEntry, event: Event): Promise<void> {
    event.stopPropagation();
    const rootPath = this.workspaceStore.rootPath();
    if (!rootPath) {
      return;
    }
    try {
      await HistoryService.Delete(rootPath, entry.ID);
      this.entries.update((entries) => entries.filter((candidate) => candidate.ID !== entry.ID));
    } catch (error) {
      this.errorMessage.set(error instanceof Error ? error.message : String(error));
    }
  }

  protected askClear(): void {
    this.confirmingClear.set(true);
  }

  protected cancelClear(): void {
    this.confirmingClear.set(false);
  }

  protected async clear(): Promise<void> {
    const workspaceRoot = this.workspaceStore.rootPath();
    if (!workspaceRoot || this.isClearing()) {
      return;
    }

    this.isClearing.set(true);
    this.errorMessage.set(null);

    try {
      await HistoryService.Clear(workspaceRoot);
      this.search += 1;
      this.facets.set(null);
      this.entries.set([]);
      this.hasMore.set(false);
      this.confirmingClear.set(false);
    } catch (error) {
      this.errorMessage.set(describeError(error));
    } finally {
      this.isClearing.set(false);
    }
  }

  protected statusClass(statusCode: number): string {
    if (statusCode >= 500) {
      return 'server-error';
    }
    if (statusCode >= 400) {
      return 'client-error';
    }
    return 'success';
  }

  protected formatDate(value: string): string {
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) {
      return value;
    }
    return date.toLocaleString(currentLanguage());
  }

  protected formatSize(bytes: number): string {
    if (bytes < 1024) {
      return `${bytes} B`;
    }
    if (bytes < 1024 * 1024) {
      return `${(bytes / 1024).toFixed(1)} kB`;
    }
    return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
  }
}

function describeError(error: unknown): string {
  if (error instanceof Error) {
    return error.message;
  }
  return String(error);
}
