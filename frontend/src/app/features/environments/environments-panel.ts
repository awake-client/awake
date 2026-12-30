import { Component, DestroyRef, computed, inject, signal } from '@angular/core';
import { ActivatedRoute } from '@angular/router';
import * as EnvironmentsService from '@bindings/github.com/awake-client/awake/src/features/environments/service';
import { Summary } from '@bindings/github.com/awake-client/awake/src/features/environments/models';
import * as CollectionsService from '@bindings/github.com/awake-client/awake/src/features/collections/service';
import { requestEntryCreation } from '@core/collection-events';
import { WorkspaceStore } from '@core/workspace-store';
import { EmptyState } from '@shared/empty-state';
import { Icon } from '@shared/icon';
import { Select, SelectOption } from '@shared/select';
import { ENVIRONMENTS_CHANGED_EVENT, EnvironmentEditor } from './environment-editor';
import { translate } from '@core/translations';

/**
 * Lists the environments of a scope, global or of a collection, and edits
 * the selected one.
 */
@Component({
  selector: 'app-environments-panel',
  imports: [EmptyState, Icon, EnvironmentEditor, Select],
  templateUrl: './environments-panel.html',
  styleUrl: './environments-panel.css',
})
export class EnvironmentsPanel {
  private readonly workspaceStore = inject(WorkspaceStore);

  protected readonly environments = signal<Summary[]>([]);
  /** Empty for the global environments, else the collection or folder being edited. */
  protected readonly scope = signal('');
  private readonly scopes = signal<SelectOption[]>([]);
  /** Number of environments by scope, null until they are read. */
  private readonly counts = signal<Map<string, number> | null>(null);
  protected readonly scopeOptions = computed(() => {
    const options = [{ value: '', label: translate('Global') }, ...this.scopes()];
    const scope = this.scope();
    // Named after its folder until the collections are read.
    const known = options.some((option) => option.value === scope)
      ? options
      : [...options, { value: scope, label: scope.split('/').at(-1) ?? scope }];
    const counts = this.counts();
    return counts
      ? known.map((option) => ({ ...option, count: counts.get(option.value) ?? 0 }))
      : known;
  });
  /** True when the scope is a folder of a collection, not a collection itself. */
  protected readonly isFolderScope = computed(() => this.scope().split('/').length > 2);
  /** Global environment names, to show which collection ones override them. */
  protected readonly globalNames = signal<Set<string>>(new Set());
  protected readonly selectedFileName = signal('');
  protected readonly message = signal<string | null>(null);
  protected readonly errorMessage = signal<string | null>(null);

  constructor() {
    // Opened right after a creation: show the new environment.
    const query = inject(ActivatedRoute).snapshot.queryParamMap;
    const requested = query.get('environment');
    this.scope.set(query.get('scope') ?? '');
    void this.loadEnvironments().then(() => {
      if (requested) {
        this.selectEnvironment(requested);
      }
    });
    void this.loadScopes();

    // Reload after any change, and select an environment just created from
    // the new entry dialog.
    const environmentsChanged = (event: Event) => {
      const detail = (event as CustomEvent<{ created?: string; scope?: string } | null>).detail;
      const created = detail?.created;
      if (created) {
        this.scope.set(detail?.scope ?? '');
      }
      void this.loadEnvironments().then(() => {
        if (created) {
          this.selectedFileName.set(created);
        }
      });
    };
    window.addEventListener(ENVIRONMENTS_CHANGED_EVENT, environmentsChanged);
    inject(DestroyRef).onDestroy(() =>
      window.removeEventListener(ENVIRONMENTS_CHANGED_EVENT, environmentsChanged),
    );
  }

  protected selectEnvironment(fileName: string): void {
    if (fileName !== '') {
      this.message.set(null);
      this.selectedFileName.set(fileName);
    }
  }

  protected showClone(fileName: string): void {
    this.selectedFileName.set(fileName);
    this.message.set(translate('Environment cloned.'));
  }

  protected forgetSelection(): void {
    this.selectedFileName.set('');
    this.message.set(translate('Environment deleted.'));
  }

  protected newEnvironment(): void {
    requestEntryCreation({ kind: 'environment', scope: this.scope() });
  }

  protected async selectScope(scope: string): Promise<void> {
    this.scope.set(scope);
    this.selectedFileName.set('');
    this.message.set(null);
    this.errorMessage.set(null);
    await this.loadEnvironments();
  }

  private async loadScopes(): Promise<void> {
    const rootPath = this.workspaceStore.rootPath();
    if (!rootPath) {
      return;
    }
    const [shared, privateCollections] = await Promise.all([
      CollectionsService.List(rootPath, ''),
      CollectionsService.List(rootPath, 'local'),
    ]);
    const entries = [...(shared ?? []), ...(privateCollections ?? [])];
    const result: SelectOption[] = [];
    for (const entry of entries) {
      result.push({
        value: entry.Path,
        label: entry.Path.startsWith('local/')
          ? translate('{name} (private)', { name: entry.Name })
          : entry.Name,
      });
      const children = await CollectionsService.List(rootPath, entry.Path);
      for (const child of children ?? []) {
        if (child.Kind !== 'directory') {
          continue;
        }
        // The collection tells apart folders of the same name.
        result.push({ value: child.Path, label: child.Name, hint: entry.Name });
      }
    }
    this.scopes.set(result);
  }

  private async loadEnvironments(): Promise<void> {
    const rootPath = this.workspaceStore.rootPath();
    if (!rootPath) {
      return;
    }

    try {
      this.environments.set((await EnvironmentsService.List(rootPath, this.scope())) ?? []);
      const global = this.scope() ? ((await EnvironmentsService.List(rootPath, '')) ?? []) : [];
      this.globalNames.set(new Set(global.map((environment) => environment.FileName)));
      const counts = new Map<string, number>();
      for (const { Scope } of (await EnvironmentsService.ListAll(rootPath)) ?? []) {
        counts.set(Scope, (counts.get(Scope) ?? 0) + 1);
      }
      this.counts.set(counts);
    } catch (error) {
      this.errorMessage.set(error instanceof Error ? error.message : String(error));
    }
  }
}
