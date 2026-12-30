import {
  Component,
  computed,
  effect,
  inject,
  input,
  output,
  signal,
  untracked,
} from '@angular/core';
import { FormsModule } from '@angular/forms';
import * as EnvironmentsService from '@bindings/github.com/awake-client/awake/src/features/environments/service';
import { Environment } from '@bindings/github.com/awake-client/awake/src/features/environments/models';
import * as SecretsService from '@bindings/github.com/awake-client/awake/src/features/secrets/service';
import { SecretState } from '@bindings/github.com/awake-client/awake/src/features/secrets/models';
import { Bitwarden } from '@core/bitwarden';
import { Confirmation } from '@core/confirmation';
import { EnvironmentStore } from '@core/environment-store';
import { Prompt } from '@core/prompt';
import { WorkspaceStore } from '@core/workspace-store';
import { ColorPicker } from '@shared/color-picker';
import {
  RESERVED_VARIABLES,
  ReservedVariable,
  parseReservedValue,
  reservedVariable,
} from '@shared/environment-authentication';
import { EmptyState } from '@shared/empty-state';
import { Icon } from '@shared/icon';
import { Select, SelectOption } from '@shared/select';
import { SecretInput } from '@shared/secret-input';
import { slugify } from '@shared/slug';
import {
  CollectedVariables,
  VariableRow,
  collectVariables,
  inSavedOrder,
  lockLocalRow,
  lockRow,
  looksLikeSecret,
  plainRow,
  savedRows,
  unlockRow,
} from './variable-rows';
import { Translate } from '@shared/translate';
import { translate } from '@core/translations';

/** Shared variables live in the tracked file, local ones on this machine. */
type VariableList = 'shared' | 'local';

/** Window event sent after an environment was saved, cloned or deleted. */
export const ENVIRONMENTS_CHANGED_EVENT = 'awake:environments-changed';

/**
 * Edits one environment: its name, color and variables, secret or not, and offers
 * to clone or delete it. Used by the environments page and the edit dialog.
 */
@Component({
  selector: 'app-environment-editor',
  imports: [Translate, FormsModule, Icon, ColorPicker, EmptyState, SecretInput, Select],
  templateUrl: './environment-editor.html',
  styleUrl: './environment-editor.css',
  host: {
    '(document:click)': 'openMenu.set(null)',
    '(keydown.escape)': 'closeMenu($event)',
  },
})
export class EnvironmentEditor {
  private readonly workspaceStore = inject(WorkspaceStore);
  private readonly environmentStore = inject(EnvironmentStore);
  private readonly confirmation = inject(Confirmation);
  private readonly prompt = inject(Prompt);
  private readonly bitwarden = inject(Bitwarden);

  /** Empty for a global environment, else the collection defining it. */
  readonly scope = input('');
  readonly fileName = input.required<string>();
  /** Emitted with the file name of a new clone. */
  readonly cloned = output<string>();
  readonly deleted = output<void>();
  readonly saved = output<void>();
  /** Emitted with the new file name when a new display name moved the file. */
  readonly renamed = output<string>();

  protected readonly name = signal('');
  protected readonly color = signal('');
  protected readonly variables = signal<VariableRow[]>([]);
  /** Local overrides: git ignored, they win over the shared variables. */
  protected readonly localVariables = signal<VariableRow[]>([]);
  protected readonly localNames = computed(
    () => new Set(this.localVariables().map((variable) => variable.name.trim())),
  );
  protected readonly secretStates = signal<SecretState[]>([]);
  /** Index of the secret whose menu is open. */
  protected readonly openMenu = signal<number | null>(null);
  /** Whether the open menu has no room under its button. */
  protected readonly menuOpensUp = signal(false);
  protected readonly looksLikeSecret = looksLikeSecret;
  /** Names of the references chosen since the editor opened, by reference. */
  private readonly chosenLabels = signal<Record<string, string>>({});
  /** References as last loaded, to approve only those the user chose. */
  private savedReferences: Record<string, string> = {};
  /** Secrets in the order of the file, kept to change it only where needed. */
  private savedSecretNames: string[] = [];
  /** Variables the shared file holds in clear, which git may have kept. */
  private readonly sharedValues = signal<Record<string, string | undefined>>({});
  protected readonly isLoading = signal(false);
  protected readonly isSaving = signal(false);
  /** Whether the environment lives in a git ignored local file, not shared. */
  protected readonly isPrivate = signal(false);
  protected readonly message = signal<string | null>(null);
  protected readonly errorMessage = signal<string | null>(null);
  /** The file name always follows the display name. */
  protected readonly targetFileName = computed(() => slugify(this.name()));
  /** Shown once the editor reloads under a new file name. */
  private carriedMessage: string | null = null;
  private carriedError: string | null = null;
  /** Secrets a save could not store, put back in their fields once reloaded. */
  private carriedSecrets: Record<string, string> = {};

  /** Path of the environment file on disk, local when it is private. */
  protected readonly filePath = computed(() => this.environmentFilePath(this.fileName()));
  /** Path of the file a rename moves to, local when the environment is private. */
  protected readonly targetFilePath = computed(() =>
    this.environmentFilePath(this.targetFileName()),
  );

  private environmentFilePath(fileName: string): string {
    const directory = this.scope() ? `${this.scope()}/` : '';
    const base = this.isPrivate() ? `${fileName}.local` : fileName;
    return `${directory}environments/${base}.yaml`;
  }

  constructor() {
    effect(() => {
      const scope = this.scope();
      const fileName = this.fileName();
      untracked(() => {
        this.message.set(this.carriedMessage);
        this.carriedMessage = null;
        const error = this.carriedError;
        this.carriedError = null;
        void this.loadEnvironment(scope, fileName).then(() => {
          if (error) {
            this.errorMessage.set(error);
          }
        });
      });
    });
  }

  /** Reserved variables not declared yet, offered as shortcuts. */
  protected readonly missingReserved = computed(() => {
    const declared = new Set(
      [...this.variables(), ...this.localVariables()].map((variable) => variable.name.trim()),
    );
    return Object.values(RESERVED_VARIABLES).filter((definition) => !declared.has(definition.name));
  });

  protected reserved(name: string): ReservedVariable | null {
    return reservedVariable(name);
  }

  protected selectOptions(definition: ReservedVariable): SelectOption[] {
    return definition.options.map((option) => ({ ...option, hint: option.value }));
  }

  /** The option matching a value written in another accepted spelling. */
  protected reservedValue(variable: VariableRow): string {
    return parseReservedValue(variable.name, variable.value) ?? variable.value.trim();
  }

  protected addReserved(name: string): void {
    const definition = RESERVED_VARIABLES[name];
    this.variables.update((variables) => [
      ...variables,
      plainRow(name, definition?.options[0]?.value ?? ''),
    ]);
  }

  protected toggleSecret(index: number): void {
    const lists = { variables: this.variables(), localVariables: this.localVariables() };
    const row = lists.variables[index];
    const changed = row.isSecret ? unlockRow(lists, index) : lockRow(lists, index);
    this.variables.set(changed.variables);
    this.localVariables.set(changed.localVariables);
  }

  /** Moves a local override into a secret of the keychain. */
  protected lockLocal(index: number): void {
    const changed = lockLocalRow(
      { variables: this.variables(), localVariables: this.localVariables() },
      index,
    );
    this.variables.set(changed.variables);
    this.localVariables.set(changed.localVariables);
  }

  /** True when git may have kept the value of a variable made secret. */
  protected wasShared(row: VariableRow): boolean {
    const before = row.replaced?.row;
    return (
      row.isSecret &&
      !this.isPrivate() &&
      !!before &&
      !before.isSecret &&
      !!this.sharedValues()[before.name.trim()]
    );
  }

  protected toggleMenu(event: Event, index: number): void {
    event.stopPropagation();
    const button = event.currentTarget as HTMLElement;
    this.menuOpensUp.set(button.getBoundingClientRect().bottom + 190 > window.innerHeight);
    this.openMenu.update((open) => (open === index ? null : index));
  }

  /** Escape closes the menu, and not the dialog around the editor. */
  protected closeMenu(event: Event): void {
    if (this.openMenu() !== null) {
      event.preventDefault();
      event.stopPropagation();
      this.openMenu.set(null);
    }
  }

  protected addVariable(list: VariableList = 'shared'): void {
    this.rows(list).update((variables) => [...variables, plainRow()]);
  }

  protected updateVariable(
    index: number,
    field: 'name' | 'value',
    value: string,
    list: VariableList = 'shared',
  ): void {
    this.rows(list).update((variables) =>
      variables.map((variable, position) =>
        position === index ? { ...variable, [field]: value } : variable,
      ),
    );
  }

  protected removeVariable(index: number, list: VariableList = 'shared'): void {
    this.rows(list).update((variables) =>
      variables.filter((_variable, position) => position !== index),
    );
  }

  private rows(list: VariableList) {
    return list === 'local' ? this.localVariables : this.variables;
  }

  protected async chooseReference(index: number): Promise<void> {
    const chosen = await this.bitwarden.choose();
    if (!chosen) {
      return;
    }
    this.chosenLabels.update((labels) => ({ ...labels, [chosen.reference]: chosen.label }));
    this.setReference(index, chosen.reference);
  }

  protected useKeychain(index: number): void {
    this.setReference(index, '');
  }

  private setReference(index: number, reference: string): void {
    this.variables.update((variables) =>
      variables.map((variable, position) =>
        position === index ? { ...variable, reference } : variable,
      ),
    );
  }

  private secretState(row: VariableRow): SecretState | undefined {
    return this.secretStates().find((state) => state.Name === row.name.trim());
  }

  /** Names what a reference points to, or shows it when its name is unknown. */
  protected referenceLabel(row: VariableRow): string {
    const state = this.secretState(row);
    return (
      this.chosenLabels()[row.reference] ||
      (state?.Reference === row.reference ? state.Label : '') ||
      row.reference
    );
  }

  /** Describes the reference in use, which a local file may have replaced. */
  protected referenceState(row: VariableRow): {
    label: string;
    approvable: boolean;
    ready: boolean;
  } {
    const state = this.secretState(row);
    const edited = row.reference.trim();
    if (!state?.Reference || edited !== (this.savedReferences[row.name.trim()] ?? '')) {
      return { label: translate('Not saved'), approvable: false, ready: false };
    }
    const origin =
      state.Reference === edited
        ? translate('Password manager')
        : translate('Replaced by your local file');
    return state.IsApproved
      ? { label: origin, approvable: false, ready: true }
      : { label: translate('Waiting for your approval'), approvable: true, ready: false };
  }

  /** True when a local file points a secret of the keychain to a vault. */
  protected localReference(row: VariableRow): string {
    return row.reference ? '' : (this.secretState(row)?.Reference ?? '');
  }

  protected async approveReference(name: string): Promise<void> {
    const rootPath = this.workspaceStore.rootPath();
    const reference = this.secretStates().find((state) => state.Name === name)?.Reference;
    if (!rootPath || !reference) {
      return;
    }
    const confirmed = await this.confirmation.ask({
      title: translate('Let this workspace read {name}?', { name }),
      message: translate(
        'It is read from {reference}. The requests and scripts of this workspace can send the value to any server.',
        { reference },
      ),
      confirmLabel: translate('Approve'),
    });
    if (!confirmed) {
      return;
    }

    this.errorMessage.set(null);
    try {
      await SecretsService.ApproveReferences(rootPath, [{ Reference: reference, Label: '' }]);
      await this.loadSecretStates();
    } catch (error) {
      this.errorMessage.set(describeError(error));
    }
  }

  protected secretIsSet(row: VariableRow): boolean {
    return this.secretState(row)?.IsSet ?? false;
  }

  /** Saves the environment, as the Save button does; used by Ctrl+S / Cmd+S. */
  save(): Promise<void> {
    return this.saveEnvironment();
  }

  protected async saveEnvironment(): Promise<void> {
    const rootPath = this.workspaceStore.rootPath();
    const fileName = this.fileName();
    if (!rootPath || this.isSaving()) {
      return;
    }

    let collected: CollectedVariables;
    let localVariables: Record<string, string>;
    try {
      collected = collectVariables(this.variables());
      localVariables = collectVariables(this.localVariables(), 'local override').variables;
    } catch (error) {
      this.errorMessage.set(describeError(error));
      return;
    }
    const environment = this.toEnvironment(collected);
    if (!environment) {
      return;
    }
    for (const secretName of collected.secretNames) {
      if (Object.hasOwn(localVariables, secretName)) {
        this.errorMessage.set(
          translate('{name} is a secret: remove its local override, or use the lock beside it.', {
            name: secretName,
          }),
        );
        return;
      }
    }
    const exposed = this.variables()
      .filter((row) => this.wasShared(row))
      .map((row) => row.name.trim());

    const targetFileName = this.targetFileName();
    if (targetFileName === '') {
      this.errorMessage.set(translate('Choose a name with at least one letter or digit.'));
      return;
    }

    this.isSaving.set(true);
    this.errorMessage.set(null);
    this.message.set(null);

    try {
      // Rename first, so a name already taken stops the save before anything
      // is written.
      if (targetFileName !== fileName) {
        await this.renameFile(rootPath, fileName, targetFileName);
      }
      if (this.isPrivate()) {
        await EnvironmentsService.SavePrivate(rootPath, this.scope(), targetFileName, environment);
      } else {
        await EnvironmentsService.Save(rootPath, this.scope(), targetFileName, environment);
        await EnvironmentsService.SaveLocal(rootPath, this.scope(), targetFileName, localVariables);
      }
      // Choosing a reference is allowing it; those that came with the file
      // still wait for an approval.
      const chosen = Object.entries(environment.SecretReferences ?? {}).flatMap(
        ([name, reference]) =>
          reference && reference !== this.savedReferences[name]
            ? [{ Reference: reference, Label: this.chosenLabels()[reference] ?? '' }]
            : [],
      );
      if (chosen.length > 0) {
        await SecretsService.ApproveReferences(rootPath, chosen);
      }
      // The keychain only takes the secrets the saved file declares.
      const failure = await this.storeSecrets(rootPath, targetFileName, collected.secretValues);
      notifyEnvironmentsChanged();
      this.saved.emit();
      const warning =
        exposed.length > 0
          ? ' ' +
            translate('If {names} was ever committed, git still has the old value: change it.', {
              names: exposed.join(', '),
            })
          : '';
      if (targetFileName !== fileName) {
        this.carriedMessage = failure
          ? null
          : translate('Environment saved as {file}.', { file: `${targetFileName}.yaml` }) + warning;
        this.carriedError = failure;
        this.renamed.emit(targetFileName);
      } else {
        await this.loadEnvironment(this.scope(), fileName);
        if (failure) {
          this.errorMessage.set(failure);
        } else {
          this.message.set(translate('Environment saved.') + warning);
        }
      }
    } catch (error) {
      this.errorMessage.set(
        describeError(error).includes('already exists')
          ? translate(
              'Another environment already uses the file {name}.yaml. Choose another name.',
              { name: targetFileName },
            )
          : describeError(error),
      );
    } finally {
      this.isSaving.set(false);
    }
  }

  /**
   * Stores the values typed for secrets. Those that fail go back in their
   * fields after the reload, since the file no longer holds them; the error is
   * returned.
   */
  private async storeSecrets(
    rootPath: string,
    fileName: string,
    values: Record<string, string>,
  ): Promise<string | null> {
    let failure: string | null = null;
    this.carriedSecrets = {};
    for (const [name, value] of Object.entries(values)) {
      try {
        await SecretsService.SetSecret(rootPath, this.scope(), fileName, name, value);
      } catch (error) {
        this.carriedSecrets[name] = value;
        failure = translate(
          'The environment is saved, but not the value of {name}, still in its field: {error}',
          { name, error: describeError(error) },
        );
      }
    }
    return failure;
  }

  /** Moves the files, the secret values and the selection to a new file name. */
  private async renameFile(
    rootPath: string,
    fileName: string,
    targetFileName: string,
  ): Promise<void> {
    await EnvironmentsService.Rename(rootPath, this.scope(), fileName, targetFileName);
    await SecretsService.MoveSecrets(rootPath, this.scope(), fileName, targetFileName);
    if (this.environmentStore.selected() === fileName) {
      this.environmentStore.select(targetFileName);
    }
  }

  /**
   * Copies the environment as saved, its local overrides and its stored
   * secret values, under a name the user chooses.
   */
  protected async cloneEnvironment(): Promise<void> {
    const rootPath = this.workspaceStore.rootPath();
    const sourceFileName = this.fileName();
    if (!rootPath) {
      return;
    }

    const name = await this.prompt.ask({
      title: translate('Clone “{name}”', { name: this.name() || sourceFileName }),
      message: translate(
        'The copy gets the saved variables, local overrides and stored secrets. Unsaved changes are not copied.',
      ),
      label: translate('Name of the copy'),
      icon: 'copy',
      value: translate('{name} copy', { name: this.name() || sourceFileName }),
      confirmLabel: translate('Clone environment'),
    });
    if (name === null) {
      return;
    }

    const targetFileName = slugify(name);
    if (targetFileName === '') {
      this.errorMessage.set(translate('Choose a name with at least one letter or digit.'));
      return;
    }

    this.errorMessage.set(null);
    this.message.set(null);

    try {
      await EnvironmentsService.Clone(rootPath, this.scope(), sourceFileName, targetFileName, name);
    } catch (error) {
      this.errorMessage.set(
        describeError(error).includes('already exists')
          ? translate('An environment named {name} already exists.', { name: targetFileName })
          : describeError(error),
      );
      return;
    }

    notifyEnvironmentsChanged();
    try {
      await SecretsService.CopySecrets(rootPath, this.scope(), sourceFileName, targetFileName);
    } catch (error) {
      this.errorMessage.set(
        translate('Cloned, but the secret values were not copied: {error}', {
          error: describeError(error),
        }),
      );
    }
    this.cloned.emit(targetFileName);
  }

  /**
   * Deletes the environment after confirmation, together with its local
   * overrides and the secret values stored in the keychain.
   */
  protected async deleteEnvironment(): Promise<void> {
    const rootPath = this.workspaceStore.rootPath();
    const fileName = this.fileName();
    if (!rootPath) {
      return;
    }

    const targetFile = this.isPrivate() ? `${fileName}.local.yaml` : `${fileName}.yaml`;
    const path = `${this.scope() ? `${this.scope()}/` : ''}environments/${targetFile}`;
    const message = this.isPrivate()
      ? translate('{path} and its stored secret values will be removed.', { path })
      : translate('{path}, its local overrides and its stored secret values will be removed.', {
          path,
        });

    const confirmed = await this.confirmation.ask({
      title: translate('Delete the environment “{name}”?', { name: this.name() || fileName }),
      message,
      confirmLabel: translate('Delete environment'),
      danger: true,
    });
    if (!confirmed) {
      return;
    }

    this.errorMessage.set(null);
    this.message.set(null);

    try {
      // The saved secrets, whatever was changed here since.
      for (const state of this.secretStates()) {
        if (state.IsSet && this.savedSecretNames.includes(state.Name)) {
          await SecretsService.DeleteSecret(rootPath, this.scope(), fileName, state.Name);
        }
      }
      await EnvironmentsService.Delete(rootPath, this.scope(), fileName);
      if (this.environmentStore.selected() === fileName) {
        this.environmentStore.select('');
      }
      notifyEnvironmentsChanged();
      this.deleted.emit();
    } catch (error) {
      this.errorMessage.set(describeError(error));
    }
  }

  protected async clearSecret(name: string): Promise<void> {
    const rootPath = this.workspaceStore.rootPath();
    if (!rootPath) {
      return;
    }

    this.errorMessage.set(null);
    this.message.set(null);

    try {
      await SecretsService.DeleteSecret(rootPath, this.scope(), this.fileName(), name);
      await this.loadSecretStates();
      notifyEnvironmentsChanged();
      this.message.set(translate('Secret {name} cleared.', { name }));
    } catch (error) {
      this.errorMessage.set(describeError(error));
    }
  }

  private toEnvironment(collected: CollectedVariables): Environment | null {
    const name = this.name().trim();
    if (name === '') {
      this.errorMessage.set(translate('An environment needs a name.'));
      return null;
    }
    return {
      Name: name,
      Variables: collected.variables,
      SecretVariables: inSavedOrder(collected.secretNames, this.savedSecretNames),
      SecretReferences: collected.secretReferences,
      Color: this.color(),
    };
  }

  private async loadEnvironment(scope: string, fileName: string): Promise<void> {
    const rootPath = this.workspaceStore.rootPath();
    if (!rootPath || fileName === '') {
      return;
    }

    this.isLoading.set(true);
    this.errorMessage.set(null);

    try {
      const resolved = await EnvironmentsService.Load(rootPath, scope, fileName);
      this.name.set(resolved.Name);
      this.isPrivate.set(resolved.Private);
      this.color.set(
        resolved.Private ? (resolved.Local?.Color ?? '') : (resolved.Shared.Color ?? ''),
      );
      const saved = resolved.Private ? resolved.Local : resolved.Shared;
      this.savedSecretNames = saved?.SecretVariables ?? [];
      this.savedReferences = Object.fromEntries(
        Object.entries(saved?.SecretReferences ?? {}).map(([name, reference]) => [
          name,
          reference ?? '',
        ]),
      );
      const carried = this.carriedSecrets;
      this.carriedSecrets = {};
      this.sharedValues.set(resolved.Private ? {} : (resolved.Shared.Variables ?? {}));
      this.variables.set(
        savedRows(saved?.Variables, this.savedSecretNames, this.savedReferences).map((row) =>
          row.isSecret ? { ...row, value: carried[row.name] ?? '' } : row,
        ),
      );
      this.localVariables.set(resolved.Private ? [] : savedRows(resolved.Local?.Variables));
      this.openMenu.set(null);
      await this.loadSecretStates();
    } catch (error) {
      this.errorMessage.set(describeError(error));
    } finally {
      this.isLoading.set(false);
    }
  }

  private async loadSecretStates(): Promise<void> {
    const rootPath = this.workspaceStore.rootPath();
    if (!rootPath) {
      return;
    }

    try {
      this.secretStates.set(
        (await SecretsService.SecretStates(rootPath, this.scope(), this.fileName())) ?? [],
      );
    } catch (error) {
      this.errorMessage.set(describeError(error));
    }
  }
}

/** Tells the picker and the environments page to reload. */
export function notifyEnvironmentsChanged(): void {
  window.dispatchEvent(new Event(ENVIRONMENTS_CHANGED_EVENT));
}

function describeError(error: unknown): string {
  if (error instanceof Error) {
    return error.message;
  }
  return String(error);
}
