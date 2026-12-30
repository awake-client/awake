import { Component, ElementRef, effect, inject, signal, viewChild } from '@angular/core';
import { Bitwarden } from '@core/bitwarden';
import { Icon } from './icon';

/**
 * Asks to unlock the Bitwarden vault, with the master password or through the
 * Bitwarden app. It stays open until an attempt succeeds or the user cancels.
 */
@Component({
  selector: 'app-bitwarden-dialog',
  imports: [Icon],
  template: `
    <dialog
      #dialog
      class="unlock"
      aria-labelledby="bitwarden-title"
      (cancel)="$event.preventDefault(); cancel()"
    >
      @if (bitwarden.isAsking()) {
        <form (submit)="$event.preventDefault(); unlock()">
          <div class="body">
            <span class="badge" aria-hidden="true"><app-icon name="lock" [size]="16" /></span>
            <div class="text">
              <h2 id="bitwarden-title">Unlock Bitwarden</h2>
              <p>A secret is kept in your Bitwarden vault.</p>
              <label class="field">
                <span class="field-label">Master password</span>
                <input
                  #input
                  type="password"
                  autocomplete="off"
                  [disabled]="isBusy()"
                  [value]="password()"
                  (input)="password.set(inputValue($event))"
                />
              </label>
              @if (errorMessage(); as text) {
                <p class="error" role="alert">{{ text }}</p>
              }
              <p class="note">
                Awake hands the password to the Bitwarden command line client and does not keep it.
                The vault locks again after 15 minutes without use. A session opened in a terminal
                ends.
              </p>
            </div>
          </div>
          <footer>
            <button
              type="button"
              class="btn"
              title="With Touch ID or Windows Hello; the Bitwarden app must be open"
              [disabled]="isBusy()"
              (click)="unlockWithApp()"
            >
              Use the Bitwarden app
            </button>
            <span class="spacer"></span>
            <button type="button" class="btn btn-ghost" (click)="cancel()">Cancel</button>
            <button
              type="submit"
              class="btn btn-primary"
              [disabled]="isBusy() || password() === ''"
            >
              {{ isBusy() ? 'Unlocking…' : 'Unlock' }}
            </button>
          </footer>
        </form>
      }
    </dialog>
  `,
  styles: `
    .unlock {
      width: min(440px, calc(100vw - 48px));
      padding: 0;
      border: none;
      border-radius: var(--radius-xl);
      background: var(--color-surface);
      color: var(--color-text);
      box-shadow: var(--shadow-raised);
    }
    .unlock::backdrop {
      background: var(--color-backdrop);
      backdrop-filter: blur(3px);
    }
    .body {
      display: flex;
      gap: 14px;
      padding: 22px 22px 18px;
    }
    .badge {
      display: inline-flex;
      align-items: center;
      justify-content: center;
      flex: 0 0 auto;
      width: 34px;
      height: 34px;
      border-radius: var(--radius-md);
      background: var(--color-accent-soft);
      color: var(--color-accent);
    }
    .text {
      flex: 1;
      min-width: 0;
    }
    h2 {
      margin: 4px 0 6px;
      font-size: var(--text-md);
      font-weight: 650;
      color: var(--color-text-strong);
    }
    p {
      margin: 0 0 12px;
      line-height: 1.55;
      color: var(--color-text-muted);
      overflow-wrap: anywhere;
    }
    .field {
      display: flex;
      flex-direction: column;
      gap: 6px;
      margin-top: 4px;
    }
    .field-label {
      font-size: var(--text-sm);
      color: var(--color-text-subtle);
    }
    input {
      width: 100%;
      height: var(--control-height);
      padding: 0 10px;
      border: 1px solid var(--color-border);
      border-radius: var(--radius-sm);
      background: var(--color-background);
      color: var(--color-text-strong);
    }
    input:focus {
      border-color: var(--color-accent-border);
      outline: none;
    }
    footer {
      display: flex;
      align-items: center;
      gap: 8px;
      padding: 12px 22px;
      border-top: 1px solid var(--color-border);
      background: color-mix(in srgb, var(--color-window) 35%, var(--color-surface));
    }
    .spacer {
      flex: 1;
    }
    .note {
      margin: 10px 0 0;
      font-size: var(--text-sm);
      color: var(--color-text-subtle);
    }
    .error {
      margin: 10px 0 0;
      color: var(--color-danger);
    }
  `,
})
export class BitwardenDialog {
  protected readonly bitwarden = inject(Bitwarden);
  protected readonly password = signal('');
  protected readonly isBusy = signal(false);
  protected readonly errorMessage = signal<string | null>(null);
  private readonly dialog = viewChild.required<ElementRef<HTMLDialogElement>>('dialog');
  private readonly input = viewChild<ElementRef<HTMLInputElement>>('input');

  constructor() {
    effect(() => {
      const isAsking = this.bitwarden.isAsking() !== null;
      const dialog = this.dialog().nativeElement;
      this.password.set('');
      this.errorMessage.set(null);
      if (isAsking && !dialog.open) {
        dialog.showModal();
        setTimeout(() => this.input()?.nativeElement.focus());
      } else if (!isAsking && dialog.open) {
        dialog.close();
      }
    });
  }

  protected inputValue(event: Event): string {
    return (event.target as HTMLInputElement).value;
  }

  protected unlock(): Promise<void> {
    const password = this.password();
    return password === ''
      ? Promise.resolve()
      : this.attempt(() => this.bitwarden.unlock(password));
  }

  protected unlockWithApp(): Promise<void> {
    return this.attempt(() => this.bitwarden.unlockWithApp());
  }

  protected cancel(): void {
    this.bitwarden.answer(false);
  }

  private async attempt(unlock: () => Promise<void>): Promise<void> {
    if (this.isBusy()) {
      return;
    }
    const asked = this.bitwarden.isAsking();
    this.isBusy.set(true);
    this.errorMessage.set(null);
    try {
      await unlock();
      // The user may have cancelled, or another request asked, meanwhile.
      if (this.bitwarden.isAsking() === asked) {
        this.bitwarden.answer(true);
      }
    } catch (error) {
      this.errorMessage.set(describeError(error));
    } finally {
      this.isBusy.set(false);
    }
  }
}

function describeError(error: unknown): string {
  const message = error instanceof Error ? error.message : String(error);
  return message.replace(/^bitwarden: /, '');
}
