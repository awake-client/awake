import { Component, DestroyRef, computed, inject, signal } from '@angular/core';
import { Router } from '@angular/router';
import * as GitService from '@bindings/github.com/awake-client/awake/src/features/git/service';
import * as InteropService from '@bindings/github.com/awake-client/awake/src/features/interop/service';
import {
  DetectedApplications,
  Format,
  ImportResult,
  PostmanCloudCollection,
} from '@bindings/github.com/awake-client/awake/src/features/interop/models';
import * as WorkspaceService from '@bindings/github.com/awake-client/awake/src/features/workspace/service';
import {
  Configuration,
  Mode,
} from '@bindings/github.com/awake-client/awake/src/features/workspace/models';
import { chooseDirectory, chooseFile } from '@core/dialogs';
import { ThemePreference, ThemeStore } from '@core/theme-store';
import { WorkspaceStore } from '@core/workspace-store';
import { Icon, IconName } from '@shared/icon';
import {
  ImportOutcome,
  ImportSummary,
  markSetupDone,
  repositoryName,
  summarizeImports,
} from './setup-state';
import { LanguageSelect } from '@shared/language-select';
import { Translate } from '@shared/translate';
import { translate } from '@core/translations';

type Step = 'welcome' | 'workspace' | 'import' | 'done';
type WorkspaceChoice = 'create' | 'clone';

const STEPS: { id: Step; label: string }[] = [
  { id: 'welcome', label: translate('Welcome') },
  { id: 'workspace', label: translate('Workspace') },
  { id: 'import', label: translate('Import') },
  { id: 'done', label: translate('Ready') },
];

const THEME_CHOICES: { id: ThemePreference; label: string; icon: IconName }[] = [
  { id: 'system', label: translate('System'), icon: 'monitor' },
  { id: 'light', label: translate('Light'), icon: 'sun' },
  { id: 'dark', label: translate('Dark'), icon: 'moon' },
];

/** A collection the setup can import: from Bruno, a file or a folder. */
interface ImportSource {
  label: string;
  path: string;
  format: Format;
  detail: string;
}

const DEFAULT_WORKSPACE_NAME = translate('My APIs');

/**
 * The first launch: picks a theme, creates or clones the first workspace,
 * and brings over the collections of Bruno and Postman when they are on this
 * computer. Every step can be skipped; the workspace picker stays one click
 * away.
 */
@Component({
  selector: 'app-first-run-setup',
  imports: [LanguageSelect, Translate, Icon],
  templateUrl: './first-run-setup.html',
  styleUrl: './first-run-setup.css',
})
export class FirstRunSetup {
  private readonly router = inject(Router);
  private readonly workspaceStore = inject(WorkspaceStore);
  protected readonly theme = inject(ThemeStore);

  protected readonly steps = STEPS;
  protected readonly themeChoices = THEME_CHOICES;
  protected readonly step = signal<Step>('welcome');
  protected readonly stepIndex = computed(() => STEPS.findIndex((step) => step.id === this.step()));
  protected readonly isBusy = signal(false);
  protected readonly errorMessage = signal<string | null>(null);

  // Detection ------------------------------------------------------------------

  protected readonly detected = signal<DetectedApplications | null>(null);
  protected readonly brunoCollections = computed(() => this.detected()?.Bruno.Collections ?? []);
  protected readonly foundApplications = computed(() => {
    const detected = this.detected();
    const found: string[] = [];
    if (detected?.Bruno.Installed) {
      const count = detected.Bruno.Collections?.length ?? 0;
      found.push(
        count > 0
          ? translate(
              '{count, plural, =1 {Bruno ({count} collection)} other {Bruno ({count} collections)}}',
              { count: count },
            )
          : 'Bruno',
      );
    }
    if (detected?.Postman.Installed) {
      found.push('Postman');
    }
    return found;
  });

  // Workspace ------------------------------------------------------------------

  protected readonly choice = signal<WorkspaceChoice>('create');
  protected readonly name = signal(DEFAULT_WORKSPACE_NAME);
  protected readonly location = signal('');
  /** Once the person edits the location, it no longer follows the name. */
  private locationEdited = false;
  protected readonly useGit = signal(true);
  protected readonly remote = signal('');
  protected readonly cloneUrl = signal('');
  protected readonly cloneLocation = signal('');
  private cloneLocationEdited = false;
  private suggestionTimer: ReturnType<typeof setTimeout> | undefined;
  protected readonly workspace = signal<{ rootPath: string; configuration: Configuration } | null>(
    null,
  );

  // Import ---------------------------------------------------------------------

  /** Extra folders and files the person added, beside what was detected. */
  protected readonly extraSources = signal<ImportSource[]>([]);
  protected readonly selectedPaths = signal<ReadonlySet<string>>(new Set());
  protected readonly postmanKey = signal('');
  protected readonly postmanCollections = signal<PostmanCloudCollection[] | null>(null);
  protected readonly selectedPostman = signal<ReadonlySet<string>>(new Set());
  protected readonly postmanEnvironments = signal(true);
  /** Postman's section shows when Postman is installed, or on request. */
  protected readonly postmanRequested = signal(false);
  protected readonly showPostman = computed(
    () => this.postmanRequested() || (this.detected()?.Postman.Installed ?? false),
  );
  protected readonly postmanError = signal<string | null>(null);
  protected readonly isListingPostman = signal(false);
  protected readonly importProgress = signal<string | null>(null);
  protected readonly summary = signal<ImportSummary | null>(null);
  protected readonly showWarnings = signal(false);

  protected readonly sources = computed<ImportSource[]>(() => [
    ...this.brunoCollections().map((collection) => ({
      label: collection.Name,
      path: collection.Path,
      format: Format.FormatBruno,
      detail: collection.Path,
    })),
    ...this.extraSources(),
  ]);
  protected readonly selectionCount = computed(
    () => this.selectedPaths().size + this.selectedPostman().size,
  );

  constructor() {
    void this.detect();
    void this.suggestLocation();
    inject(DestroyRef).onDestroy(() => clearTimeout(this.suggestionTimer));
  }

  private async detect(): Promise<void> {
    try {
      const detected = await InteropService.DetectApplications();
      this.detected.set(detected);
      // Everything found is offered, checked: unchecking is one click.
      this.selectedPaths.set(new Set((detected.Bruno.Collections ?? []).map((item) => item.Path)));
    } catch {
      this.detected.set(null);
    }
  }

  // Navigation -----------------------------------------------------------------

  protected goTo(step: Step): void {
    this.errorMessage.set(null);
    this.step.set(step);
  }

  /** Leaves the setup for the workspace picker. */
  protected async skip(): Promise<void> {
    markSetupDone();
    await this.router.navigate(['/']);
  }

  protected async finish(): Promise<void> {
    markSetupDone();
    await this.router.navigate(['/workspace']);
  }

  // Workspace step -------------------------------------------------------------

  protected inputValue(event: Event): string {
    return (event.target as HTMLInputElement).value;
  }

  protected setName(value: string): void {
    this.name.set(value);
    this.scheduleSuggestion();
  }

  protected setLocation(value: string): void {
    this.location.set(value);
    this.locationEdited = true;
  }

  protected setCloneUrl(value: string): void {
    this.cloneUrl.set(value);
    this.scheduleSuggestion();
  }

  protected setCloneLocation(value: string): void {
    this.cloneLocation.set(value);
    this.cloneLocationEdited = true;
  }

  private scheduleSuggestion(): void {
    clearTimeout(this.suggestionTimer);
    this.suggestionTimer = setTimeout(() => void this.suggestLocation(), 250);
  }

  /** Proposes a free folder under Documents/Awake, named after the workspace. */
  private async suggestLocation(): Promise<void> {
    try {
      if (!this.locationEdited) {
        this.location.set(await WorkspaceService.SuggestLocation(this.name()));
      }
      const repository = repositoryName(this.cloneUrl());
      if (!this.cloneLocationEdited && repository) {
        this.cloneLocation.set(await WorkspaceService.SuggestLocation(repository));
      }
    } catch {
      // The person can still type or browse for a folder.
    }
  }

  protected async browse(target: 'create' | 'clone'): Promise<void> {
    const current = target === 'create' ? this.location() : this.cloneLocation();
    const directory = await chooseDirectory({
      title:
        target === 'create'
          ? translate('Choose the workspace folder')
          : translate('Choose where to clone'),
      buttonText: translate('Choose'),
      directory: current,
    }).catch(() => null);
    if (directory === null) {
      return;
    }
    if (target === 'create') {
      this.setLocation(directory);
    } else {
      this.setCloneLocation(directory);
    }
  }

  protected async createWorkspace(): Promise<void> {
    const name = this.name().trim();
    const rootPath = this.location().trim();
    if (!name || !rootPath) {
      this.errorMessage.set(translate('Give the workspace a name and a folder.'));
      return;
    }

    await this.run(async () => {
      const configuration = await WorkspaceService.Create(rootPath, {
        Name: name,
        Mode: this.useGit() ? Mode.ModeTeam : Mode.ModePersonal,
        Git: null,
      });
      if (this.useGit()) {
        await GitService.Initialize(rootPath, 'main');
        const remote = this.remote().trim();
        if (remote) {
          await GitService.SetRemote(rootPath, remote);
        }
      }
      this.openWorkspace(rootPath, configuration);
    });
  }

  protected async cloneWorkspace(): Promise<void> {
    const url = this.cloneUrl().trim();
    const rootPath = this.cloneLocation().trim();
    if (!url || !rootPath) {
      this.errorMessage.set(translate('Give the repository URL and the folder to clone into.'));
      return;
    }

    await this.run(async () => {
      await GitService.Clone(url, rootPath);
      // A repository without a workspace yet receives one.
      const configuration = await WorkspaceService.OpenOrCreate(rootPath, {
        Name: repositoryName(url) || DEFAULT_WORKSPACE_NAME,
        Mode: Mode.ModeTeam,
        Git: null,
      });
      this.openWorkspace(rootPath, configuration);
    });
  }

  private openWorkspace(rootPath: string, configuration: Configuration): void {
    this.workspaceStore.open(rootPath, configuration);
    this.workspace.set({ rootPath, configuration });
    this.goTo('import');
  }

  // Import step ----------------------------------------------------------------

  protected isSelected(path: string): boolean {
    return this.selectedPaths().has(path);
  }

  protected toggle(path: string): void {
    this.selectedPaths.set(toggled(this.selectedPaths(), path));
  }

  protected selectAll(select: boolean): void {
    this.selectedPaths.set(new Set(select ? this.sources().map((source) => source.path) : []));
  }

  protected isPostmanSelected(identifier: string): boolean {
    return this.selectedPostman().has(identifier);
  }

  protected togglePostman(identifier: string): void {
    this.selectedPostman.set(toggled(this.selectedPostman(), identifier));
  }

  protected async addBrunoFolder(): Promise<void> {
    const path = await chooseDirectory({
      title: translate('Choose a Bruno collection'),
      buttonText: translate('Add'),
    }).catch(() => null);
    if (path) {
      this.addSource({ label: lastSegment(path), path, format: Format.FormatBruno, detail: path });
    }
  }

  /** A Postman or Yaak export, or an OpenAPI document; the format is read from the file. */
  protected async addFile(): Promise<void> {
    const path = await chooseFile({
      title: translate('Choose a collection file'),
      buttonText: translate('Add'),
      types: [{ name: translate('Collections (JSON, YAML)'), pattern: '*.json;*.yaml;*.yml' }],
    }).catch(() => null);
    if (path) {
      this.addSource({ label: lastSegment(path), path, format: Format.$zero, detail: path });
    }
  }

  private addSource(source: ImportSource): void {
    if (!this.sources().some((existing) => existing.path === source.path)) {
      this.extraSources.update((sources) => [...sources, source]);
    }
    this.selectedPaths.set(new Set([...this.selectedPaths(), source.path]));
  }

  protected async listPostmanCollections(): Promise<void> {
    this.postmanError.set(null);
    this.isListingPostman.set(true);
    try {
      const collections = (await InteropService.ListPostmanCollections(this.postmanKey())) ?? [];
      this.postmanCollections.set(collections);
      this.selectedPostman.set(new Set(collections.map((collection) => collection.ID)));
      if (collections.length === 0) {
        this.postmanError.set(translate('This account has no collection.'));
      }
    } catch (error) {
      this.postmanCollections.set(null);
      this.postmanError.set(describePostmanError(error));
    } finally {
      this.isListingPostman.set(false);
    }
  }

  /** Imports every selected source in turn; one failure does not stop the others. */
  protected async importSelection(): Promise<void> {
    const rootPath = this.workspace()?.rootPath;
    if (!rootPath) {
      return;
    }

    this.isBusy.set(true);
    this.errorMessage.set(null);
    const outcomes: ImportOutcome[] = [];
    const sources = this.sources().filter((source) => this.isSelected(source.path));

    for (const source of sources) {
      this.importProgress.set(translate('Importing {label}…', { label: source.label }));
      outcomes.push(
        await this.importOne(source.label, () =>
          InteropService.Import(rootPath, source.path, source.format),
        ),
      );
    }

    const postmanIdentifiers = [...this.selectedPostman()];
    if (postmanIdentifiers.length > 0) {
      this.importProgress.set(
        translate(
          '{count, plural, =1 {Downloading {count} collection from Postman…} other {Downloading {count} collections from Postman…}}',
          { count: postmanIdentifiers.length },
        ),
      );
      outcomes.push(
        await this.importOne('Postman', () =>
          InteropService.ImportFromPostman(
            rootPath,
            this.postmanKey(),
            postmanIdentifiers,
            this.postmanEnvironments(),
          ),
        ),
      );
    }

    this.importProgress.set(null);
    this.isBusy.set(false);
    // The key was only needed for the download.
    this.postmanKey.set('');
    this.summary.set(summarizeImports(outcomes));
    this.goTo('done');
  }

  private async importOne(label: string, run: () => Promise<ImportResult>): Promise<ImportOutcome> {
    try {
      return { label, result: await run() };
    } catch (error) {
      return { label, error: describeError(error) };
    }
  }

  protected skipImport(): void {
    this.summary.set(null);
    this.goTo('done');
  }

  private async run(operation: () => Promise<void>): Promise<void> {
    this.isBusy.set(true);
    this.errorMessage.set(null);
    try {
      await operation();
    } catch (error) {
      this.errorMessage.set(describeError(error));
    } finally {
      this.isBusy.set(false);
    }
  }
}

function toggled(set: ReadonlySet<string>, value: string): Set<string> {
  const next = new Set(set);
  if (next.has(value)) {
    next.delete(value);
  } else {
    next.add(value);
  }
  return next;
}

function lastSegment(path: string): string {
  return path.split(/[/\\]/).filter(Boolean).pop() ?? path;
}

function describePostmanError(error: unknown): string {
  const message = describeError(error);
  if (message.includes('refused the API key')) {
    return translate('Postman refused this key. Check that it is complete and still active.');
  }
  return message;
}

function describeError(error: unknown): string {
  const message = error instanceof Error ? error.message : String(error);
  if (message.includes('configuration file already exists')) {
    return translate(
      'This folder already holds a workspace. Open it from the workspace picker instead.',
    );
  }
  if (message.includes('destination folder is not empty')) {
    return translate('This folder already has files. Choose an empty or new folder for the clone.');
  }
  return message;
}
