import {
  Component,
  DestroyRef,
  ElementRef,
  Injector,
  afterNextRender,
  computed,
  effect,
  inject,
  signal,
  untracked,
  viewChild,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import {
  NavigationEnd,
  NavigationSkipped,
  Router,
  RouterLink,
  RouterOutlet,
} from '@angular/router';
import { filter } from 'rxjs';
import { ScopedSummary } from '@bindings/github.com/awake-client/awake/src/features/environments/models';
import * as EnvironmentsService from '@bindings/github.com/awake-client/awake/src/features/environments/service';
import { EnvironmentEditing } from '@core/environment-editing';
import { EnvironmentStore } from '@core/environment-store';
import { EnvironmentDialog } from '../environments/environment-dialog';
import { GitSync } from '@core/git-sync';
import { LayoutStore, SIDEBAR_WIDTH } from '@core/layout-store';
import { Shortcuts } from '@core/shortcuts';
import { TabsStore } from '@core/tabs-store';
import { UpdateStore } from '@core/update-store';
import { WorkspaceStore } from '@core/workspace-store';
import { CollectionTree } from '@features/collections/collection-tree';
import { CommandPalette } from '@features/command-palette/command-palette';
import { NewEntryDialog } from '@features/new-entry/new-entry-dialog';
import { BitwardenDialog } from '@shared/bitwarden-dialog';
import { SettingsPage } from '@features/settings/settings-page';
import { BitwardenPicker } from '@shared/bitwarden-picker';
import { ConfirmationDialog } from '@shared/confirmation-dialog';
import { Icon, IconName } from '@shared/icon';
import { PromptDialog } from '@shared/prompt-dialog';
import { TokenViewerDialog } from '@shared/token-viewer-dialog';
import { ResizeHandle } from '@shared/resize-handle';
import { formatVersion } from '@shared/version-label';
import { collectionScopeOf, owningCollectionOf, visibleEnvironments } from './environment-scope';
import type { EnvironmentChoice } from './environment-choice';
import { EnvironmentPicker } from './environment-picker';
import { RequestTabs } from './request-tabs';
import { WorkspaceSwitcher } from './workspace-switcher';
import { Translate } from '@shared/translate';
import { translate } from '@core/translations';
import { isRightToLeft } from '@core/language';

type EnvironmentOption = EnvironmentChoice;

/** Secondary workspace tools listed under the collection tree. */
interface SidebarSection {
  route: string;
  label: string;
  icon: IconName;
}

/** Width the request pane keeps for its response toolbar. */
const SHEET_MIN_WIDTH = 600;

const SIDEBAR_SECTIONS: SidebarSection[] = [
  { route: '/workspace/assistant', label: translate('Assistant'), icon: 'sparkles' },
  { route: '/workspace/environments', label: translate('Environments'), icon: 'globe' },
  { route: '/workspace/history', label: translate('History'), icon: 'history' },
  { route: '/workspace/git', label: 'Git', icon: 'git' },
  { route: '/workspace/interop', label: translate('Import / Export'), icon: 'download' },
  { route: '/workspace/plugins', label: translate('Plugins'), icon: 'plug' },
];

/**
 * Application frame for an open workspace: collection tree on the left, the
 * selected request on the right.
 */
@Component({
  selector: 'app-workspace-shell',
  host: {
    '(window:resize)': 'clampSidebar()',
    '(document:click)': 'handleOutsideClick($event)',
    '(document:keydown.escape)': 'closeTools()',
  },
  imports: [
    Translate,
    RouterOutlet,
    RouterLink,
    CollectionTree,
    CommandPalette,
    NewEntryDialog,
    BitwardenDialog,
    BitwardenPicker,
    ConfirmationDialog,
    PromptDialog,
    TokenViewerDialog,
    RequestTabs,
    EnvironmentPicker,
    EnvironmentDialog,
    SettingsPage,
    WorkspaceSwitcher,
    ResizeHandle,
    Icon,
  ],
  templateUrl: './workspace-shell.html',
  styleUrl: './workspace-shell.css',
})
export class WorkspaceShell {
  private readonly environmentStore = inject(EnvironmentStore);
  private readonly environmentEditing = inject(EnvironmentEditing);
  private readonly workspaceStore = inject(WorkspaceStore);
  private readonly router = inject(Router);
  private readonly destroyRef = inject(DestroyRef);
  private readonly injector = inject(Injector);
  private readonly commandPalette = viewChild(CommandPalette);

  /** Created with the shell so synchronization runs while a workspace is open. */
  protected readonly gitSync = inject(GitSync);
  protected readonly tabs = inject(TabsStore);
  protected readonly layout = inject(LayoutStore);
  protected readonly shortcuts = inject(Shortcuts);
  protected readonly defaultSidebarWidth = SIDEBAR_WIDTH.default;
  protected readonly sections = SIDEBAR_SECTIONS;
  /** The workspace tools menu in the sidebar, closed by default. */
  protected readonly toolsOpen = signal(false);
  /** The settings cover the workspace until closed or until a page is opened. */
  protected readonly settingsOpen = signal(false);
  private readonly settingsButton =
    viewChild.required<ElementRef<HTMLButtonElement>>('settingsButton');
  private readonly currentUrl = signal(this.router.url);
  /** Tool matching the page on screen, if any. */
  protected readonly activeSection = computed(
    () => this.sections.find((section) => this.isSectionActive(section)) ?? null,
  );
  protected readonly workspace = this.workspaceStore.workspace;
  protected readonly rootPath = computed(() => this.workspaceStore.rootPath() ?? '');
  /** Every environment of the workspace, with its scope. */
  private readonly scopedEnvironments = signal<ScopedSummary[]>([]);
  /** Collection whose environments are offered; a request or its settings set it. */
  private readonly activeScope = signal('');
  private readonly environmentsLoaded = signal(false);
  protected readonly environments = computed(() =>
    visibleEnvironments(this.scopedEnvironments(), this.activeScope()),
  );
  /** Collection of the page on screen, receiving a new environment. */
  protected readonly environmentScope = computed(() => owningCollectionOf(this.activeScope()));
  protected readonly selectedEnvironment = this.environmentStore.selected;
  protected readonly pinnedEnvironments = this.environmentStore.pinned;
  protected readonly updates = inject(UpdateStore);
  protected readonly versionLabel = computed(() => formatVersion(this.updates.currentVersion()));
  /** Color of the active environment, shown along the top of the work area. */
  protected readonly environmentColor = computed(
    () =>
      this.environments().find((environment) => environment.FileName === this.selectedEnvironment())
        ?.Color ?? '',
  );

  protected readonly modeLabel = computed(() => {
    const mode = this.workspace()?.configuration.Mode;
    if (!mode) {
      return '';
    }
    return mode.charAt(0).toUpperCase() + mode.slice(1);
  });

  constructor() {
    this.clampSidebar();

    effect(() => {
      const rootPath = this.rootPath();
      if (rootPath) {
        void this.loadEnvironments(rootPath);
      }
    });

    // Opening a request, even the current one, from the title bar shows it.
    this.router.events
      .pipe(
        filter((event) => event instanceof NavigationEnd || event instanceof NavigationSkipped),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe(() => this.settingsOpen.set(false));

    // A request, or the settings of its collection, narrows the environments
    // offered to the global ones and those of that collection. Other pages
    // keep the collection of the last request on screen while a request tab
    // is open, and go back to the global environments once none is.
    this.activeScope.set(collectionScopeOf(this.router.url));
    this.router.events
      .pipe(
        filter((event) => event instanceof NavigationEnd),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe(() => {
        this.currentUrl.set(this.router.url);
        const scope =
          collectionScopeOf(this.router.url) ||
          (this.tabs.tabs().length > 0 ? this.activeScope() : '');
        if (scope !== this.activeScope()) {
          this.activeScope.set(scope);
          // Each scope keeps the environment last chosen in it.
          this.environmentStore.useScope(scope);
        }
      });

    // A selection hidden by the new context falls back to the default one,
    // and a context offering a single environment selects it. The selection
    // is read untracked, so choosing "No environment" afterwards sticks.
    effect(() => {
      if (!this.environmentsLoaded()) {
        return;
      }
      const options = this.environments();
      const selected = untracked(() => this.environmentStore.selected());
      if (!options.some((option) => option.FileName === selected)) {
        const fallback = this.defaultEnvironment(options);
        if (fallback !== selected) {
          this.environmentStore.select(fallback);
        }
      }
    });

    const reloadEnvironments = () => {
      const rootPath = this.rootPath();
      if (rootPath) {
        void this.loadEnvironments(rootPath);
      }
    };

    window.addEventListener('awake:environments-changed', reloadEnvironments);
    this.destroyRef.onDestroy(() =>
      window.removeEventListener('awake:environments-changed', reloadEnvironments),
    );
  }

  /** Resizes the sidebar without letting it squeeze the request pane. */
  protected resizeSidebar(x: number): void {
    const width = isRightToLeft() ? window.innerWidth - x : x;
    this.layout.setSidebarWidth(Math.min(width, this.maxSidebarWidth()));
  }

  /** Keeps the pane wide enough when the window shrinks. */
  protected clampSidebar(): void {
    const maximum = this.maxSidebarWidth();
    if (this.layout.sidebarWidth() > maximum) {
      this.layout.setSidebarWidth(maximum);
    }
  }

  private maxSidebarWidth(): number {
    return Math.max(SIDEBAR_WIDTH.minimum, window.innerWidth - SHEET_MIN_WIDTH - 8);
  }

  protected openRequest(path: string): void {
    void this.router.navigate(['/workspace/request', ...path.split('/')]);
  }

  protected openCommandPalette(): void {
    void this.commandPalette()?.open();
  }

  protected isSectionActive(section: SidebarSection): boolean {
    return this.currentUrl().startsWith(section.route);
  }

  protected closeSettings(): void {
    this.settingsOpen.set(false);
    // The button cannot take the focus back while the sidebar is inert.
    afterNextRender(() => this.settingsButton().nativeElement.focus(), {
      injector: this.injector,
    });
  }

  protected toggleTools(): void {
    this.toolsOpen.update((open) => !open);
  }

  protected closeTools(): void {
    this.toolsOpen.set(false);
  }

  /** Closes the tools menu when the click lands outside it. */
  protected handleOutsideClick(event: MouseEvent): void {
    if (!this.toolsOpen()) {
      return;
    }
    const target = event.target as HTMLElement | null;
    if (!target?.closest('.sidebar-tools')) {
      this.toolsOpen.set(false);
    }
  }

  protected editEnvironment(environment: EnvironmentOption): void {
    this.environmentEditing.open({ fileName: environment.FileName, scopes: environment.Scopes });
  }

  protected chooseEnvironment(fileName: string): void {
    this.environmentStore.select(fileName);
  }

  protected toggleEnvironmentPin(fileName: string): void {
    this.environmentStore.togglePin(fileName);
  }

  protected switchWorkspace(): void {
    this.workspaceStore.close();
    void this.router.navigate(['/']);
  }

  /** Opens the update in progress, or checks for one. */
  protected showUpdates(): void {
    if (this.updates.hint()) {
      this.updates.openDialog();
    } else {
      void this.updates.check();
    }
  }

  private async loadEnvironments(rootPath: string): Promise<void> {
    this.environmentStore.useWorkspace(rootPath);
    this.environmentStore.useScope(this.activeScope());
    // Keep the choice remembered for this collection in this workspace.
    const previousSelection = this.environmentStore.selected();

    try {
      const summaries = (await EnvironmentsService.ListAll(rootPath)) ?? [];
      this.scopedEnvironments.set(summaries);
      this.environmentsLoaded.set(true);

      const options = visibleEnvironments(summaries, this.activeScope());
      if (previousSelection && options.some((option) => option.FileName === previousSelection)) {
        this.environmentStore.select(previousSelection);
        return;
      }

      this.environmentStore.select(this.defaultEnvironment(options));
    } catch {
      this.scopedEnvironments.set([]);
      this.environmentsLoaded.set(true);
      this.environmentStore.select(previousSelection);
    }
  }

  /**
   * The environment configured as default when it is offered here, otherwise
   * the only environment offered, so a lone environment is used directly.
   */
  private defaultEnvironment(options: EnvironmentOption[]): string {
    const defaultEnvironment =
      this.workspaceStore.workspace()?.configuration.DefaultEnvironment ?? '';
    if (options.some((option) => option.FileName === defaultEnvironment)) {
      return defaultEnvironment;
    }
    return options.length === 1 ? options[0].FileName : '';
  }
}
