import { Component, inject, signal } from '@angular/core';
import * as BitwardenService from '@bindings/github.com/awake-client/awake/src/features/bitwarden/service';
import { Status } from '@bindings/github.com/awake-client/awake/src/features/bitwarden/models';
import { Bitwarden } from '@core/bitwarden';

/** The state of the Bitwarden vault, to lock, unlock and synchronize it. */
@Component({
  selector: 'app-bitwarden-settings',
  templateUrl: './bitwarden-settings.html',
  styleUrl: './settings-rows.css',
})
export class BitwardenSettings {
  private readonly bitwarden = inject(Bitwarden);
  /** Null until loaded. */
  protected readonly status = signal<Status | null>(null);
  protected readonly errorMessage = signal<string | null>(null);
  protected readonly isSynchronizing = signal(false);

  constructor() {
    void this.update(async () => undefined);
  }

  protected unlock(): Promise<void> {
    return this.update(() => this.bitwarden.ask());
  }

  protected lock(): Promise<void> {
    return this.update(() => BitwardenService.Lock());
  }

  protected async synchronize(): Promise<void> {
    this.isSynchronizing.set(true);
    await this.update(() => BitwardenService.Synchronize());
    this.isSynchronizing.set(false);
  }

  /** Runs an action on the vault, then shows its new state. */
  private async update(action: () => Promise<unknown>): Promise<void> {
    this.errorMessage.set(null);
    try {
      await action();
    } catch (error) {
      this.errorMessage.set(error instanceof Error ? error.message : String(error));
    }
    try {
      this.status.set(await BitwardenService.Status());
    } catch (error) {
      this.errorMessage.set(`Could not read the state of Bitwarden: ${String(error)}`);
    }
  }
}
