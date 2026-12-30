import { Component, inject, signal } from '@angular/core';
import {
  KeepUnlocked,
  Status,
} from '@bindings/github.com/awake-client/awake/src/features/bitwarden/models';
import { Bitwarden, describeVaultError } from '@core/bitwarden';
import { Icon } from '@shared/icon';
import { KEEP_UNLOCKED_OPTIONS } from '@shared/keep-unlocked';
import { Select } from '@shared/select';
import { Translate } from '@shared/translate';

/** The state of the Bitwarden vault, and how long it stays unlocked. */
@Component({
  selector: 'app-bitwarden-settings',
  imports: [Translate, Icon, Select],
  templateUrl: './bitwarden-settings.html',
  styleUrl: './settings-rows.css',
  styles: `
    .choice {
      flex: 0 0 230px;
    }
  `,
})
export class BitwardenSettings {
  private readonly bitwarden = inject(Bitwarden);
  protected readonly keepOptions = KEEP_UNLOCKED_OPTIONS.map(({ value, label }) => ({
    value,
    label,
  }));
  protected readonly keepAfterRestart = KeepUnlocked.KeepAfterRestart;
  /** Null until loaded. */
  protected readonly status = signal<Status | null>(null);
  protected readonly errorMessage = signal<string | null>(null);
  protected readonly isSynchronizing = signal(false);

  constructor() {
    void this.update(async () => undefined);
  }

  protected setKeepUnlocked(keep: string): Promise<void> {
    return this.update(() => this.bitwarden.setKeepUnlocked(keep as KeepUnlocked));
  }

  protected lock(): Promise<void> {
    return this.update(() => this.bitwarden.lock());
  }

  protected async synchronize(): Promise<void> {
    this.isSynchronizing.set(true);
    await this.update(() => this.bitwarden.synchronize());
    this.isSynchronizing.set(false);
  }

  /** Runs an action on the vault, then shows its new state. */
  private async update(action: () => Promise<unknown>): Promise<void> {
    this.errorMessage.set(null);
    try {
      await action();
    } catch (error) {
      this.errorMessage.set(describeVaultError(error));
    }
    try {
      this.status.set(await this.bitwarden.status());
    } catch (error) {
      this.errorMessage.set(describeVaultError(error));
    }
  }
}
