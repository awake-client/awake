import { Injectable, signal } from '@angular/core';

const STORAGE_KEY = 'awake.copyWithoutCredentials';

/** How requests are copied as code, remembered on this computer. */
@Injectable({ providedIn: 'root' })
export class CopyPreferences {
  /** Whether a copy holds the real tokens and passwords, or placeholders. */
  readonly includesCredentials = signal(localStorage.getItem(STORAGE_KEY) === null);

  setIncludesCredentials(included: boolean): void {
    this.includesCredentials.set(included);
    if (included) {
      localStorage.removeItem(STORAGE_KEY);
    } else {
      localStorage.setItem(STORAGE_KEY, 'true');
    }
  }
}
