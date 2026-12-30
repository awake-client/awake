import { Injectable, signal } from '@angular/core';
import { CancellablePromise } from '@wailsio/runtime';
import * as BitwardenService from '@bindings/github.com/awake-client/awake/src/features/bitwarden/service';
import {
  ItemSummary,
  KeepUnlocked,
  Status,
} from '@bindings/github.com/awake-client/awake/src/features/bitwarden/models';

const LOCKED_PATTERN = /bitwarden: the vault is locked/;

export function isVaultLocked(error: unknown): boolean {
  return LOCKED_PATTERN.test(error instanceof Error ? error.message : String(error));
}

/** A reference to a value of the vault, with a name people recognize. */
export interface ChosenSecret {
  reference: string;
  label: string;
}

/**
 * Unlocks the Bitwarden vault when an operation needs it, and lets the user
 * choose an item. Both dialogs are rendered once by the workspace shell.
 */
@Injectable({ providedIn: 'root' })
export class Bitwarden {
  private readonly unlocking = signal<((unlocked: boolean) => void) | null>(null);
  private readonly choosing = signal<((chosen: ChosenSecret | null) => void) | null>(null);

  readonly isAsking = this.unlocking.asReadonly();
  readonly isChoosing = this.choosing.asReadonly();

  /** Asks the user to unlock the vault; false when they cancel. */
  ask(): Promise<boolean> {
    this.unlocking()?.(false);
    return new Promise((resolve) => this.unlocking.set(resolve));
  }

  answer(unlocked: boolean): void {
    const resolve = this.unlocking();
    this.unlocking.set(null);
    resolve?.(unlocked);
  }

  /** Lets the user choose a value of the vault; null when they cancel. */
  choose(): Promise<ChosenSecret | null> {
    this.choosing()?.(null);
    return new Promise((resolve) => this.choosing.set(resolve));
  }

  choice(chosen: ChosenSecret | null): void {
    const resolve = this.choosing();
    this.choosing.set(null);
    resolve?.(chosen);
  }

  /**
   * Runs an operation that may read secrets. If the vault is locked, asks to
   * unlock it and tries once more; the first error stands when cancelled. The
   * vault then locks again, unless the user chose to keep it unlocked.
   */
  async withVault<Result>(operation: () => Promise<Result>): Promise<Result> {
    try {
      return await operation();
    } catch (error) {
      if (!isVaultLocked(error) || !(await this.ask())) {
        throw error;
      }
    }
    try {
      return await operation();
    } finally {
      await this.endUse();
    }
  }

  status(): Promise<Status> {
    return BitwardenService.Status();
  }

  setKeepUnlocked(keep: KeepUnlocked): Promise<void> {
    return BitwardenService.SetKeepUnlocked(keep);
  }

  /** Cancelling the promise stops the attempt. */
  unlock(masterPassword: string): CancellablePromise<void> {
    return BitwardenService.Unlock(masterPassword);
  }

  /** Cancelling the promise stops the attempt. */
  unlockWithApp(): CancellablePromise<void> {
    return BitwardenService.UnlockWithApp();
  }

  lock(): Promise<void> {
    return BitwardenService.Lock();
  }

  synchronize(): Promise<void> {
    return this.withVault(() => BitwardenService.Synchronize());
  }

  async items(): Promise<ItemSummary[]> {
    return (await this.withVault(() => BitwardenService.Items())) ?? [];
  }

  /** Never hides the outcome of an operation behind a failure to lock. */
  async endUse(): Promise<void> {
    try {
      await BitwardenService.EndUse();
    } catch (error) {
      console.error('Could not lock the Bitwarden vault', error);
    }
  }
}

/** Describes an error of the vault as a sentence, without its prefix. */
export function describeVaultError(error: unknown): string {
  const message = error instanceof Error ? error.message : String(error);
  const text = message.replace(/^.*bitwarden: /, '');
  return `${text.charAt(0).toUpperCase()}${text.slice(1)}${/[.!?]$/.test(text) ? '' : '.'}`;
}
