import { Injectable, signal } from '@angular/core';
import * as BitwardenService from '@bindings/github.com/awake-client/awake/src/features/bitwarden/service';

const LOCKED_PATTERN = /bitwarden: the vault is locked/;

export function isVaultLocked(error: unknown): boolean {
  return LOCKED_PATTERN.test(error instanceof Error ? error.message : String(error));
}

/**
 * Unlocks the Bitwarden vault when an operation needs it. The dialog is
 * rendered once by the workspace shell.
 */
@Injectable({ providedIn: 'root' })
export class Bitwarden {
  private readonly current = signal<((unlocked: boolean) => void) | null>(null);

  readonly isAsking = this.current.asReadonly();

  /** Asks the user to unlock the vault; false when they cancel. */
  ask(): Promise<boolean> {
    this.current()?.(false);
    return new Promise((resolve) => this.current.set(resolve));
  }

  answer(unlocked: boolean): void {
    const resolve = this.current();
    this.current.set(null);
    resolve?.(unlocked);
  }

  /**
   * Runs an operation that may read secrets. If the vault is locked, asks to
   * unlock it and tries once more; the first error stands when cancelled.
   */
  async withVault<Result>(operation: () => Promise<Result>): Promise<Result> {
    try {
      return await operation();
    } catch (error) {
      if (!isVaultLocked(error) || !(await this.ask())) {
        throw error;
      }
      return operation();
    }
  }

  unlock(masterPassword: string): Promise<void> {
    return BitwardenService.Unlock(masterPassword);
  }

  unlockWithApp(): Promise<void> {
    return BitwardenService.UnlockWithApp();
  }
}
