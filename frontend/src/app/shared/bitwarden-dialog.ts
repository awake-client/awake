import {
  Component,
  ElementRef,
  computed,
  effect,
  inject,
  signal,
  untracked,
  viewChild,
} from '@angular/core';
import { CancellablePromise } from '@wailsio/runtime';
import { Bitwarden, describeVaultError } from '@core/bitwarden';
import { Icon } from './icon';
import { KEEP_UNLOCKED_OPTIONS } from './keep-unlocked';
import { Translate } from './translate';

/**
 * Asks to unlock the Bitwarden vault, with the master password or through the
 * Bitwarden app. It stays open until an attempt succeeds or the user cancels.
 */
@Component({
  selector: 'app-bitwarden-dialog',
  imports: [Translate, Icon],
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
              <h2 i18n id="bitwarden-title">Unlock Bitwarden</h2>
              @if (isWaitingForApp()) {
                <p i18n role="status">
                  Approve in the Bitwarden app, with Touch ID or Windows Hello. It can take a few
                  seconds to appear.
                </p>
              } @else {
                <p i18n>A secret is kept in your Bitwarden vault.</p>
                <label class="field">
                  <span i18n class="field-label">Master password</span>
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
              }
              <p class="note">{{ note() }}</p>
            </div>
          </div>
          <footer>
            @if (isWaitingForApp()) {
              <button i18n type="button" class="btn" (click)="stopAttempt()">
                Use the password
              </button>
            } @else {
              <button
                i18n
                type="button"
                class="btn"
                i18n-title
                title="With Touch ID or Windows Hello; the Bitwarden app must be open"
                [disabled]="isBusy()"
                (click)="unlockWithApp()"
              >
                Use the Bitwarden app
              </button>
            }
            <span class="spacer"></span>
            <button i18n type="button" class="btn btn-ghost" (click)="cancel()">Cancel</button>
            @if (!isWaitingForApp()) {
              <button
                type="submit"
                class="btn btn-primary"
                [disabled]="isBusy() || password() === ''"
              >
                {{ isBusy() ? ('Unlocking…' | translate) : ('Unlock' | translate) }}
              </button>
            }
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
  /** The attempt in progress, if any. */
  private readonly attempt = signal<CancellablePromise<void> | null>(null);
  protected readonly isBusy = computed(() => this.attempt() !== null);
  protected readonly isWaitingForApp = signal(false);
  protected readonly errorMessage = signal<string | null>(null);
  protected readonly note = signal('');
  private readonly dialog = viewChild.required<ElementRef<HTMLDialogElement>>('dialog');
  private readonly input = viewChild<ElementRef<HTMLInputElement>>('input');

  constructor() {
    effect(() => {
      const isAsking = this.bitwarden.isAsking() !== null;
      const dialog = this.dialog().nativeElement;
      untracked(() => {
        this.stopAttempt();
        this.password.set('');
        this.errorMessage.set(null);
        if (isAsking && !dialog.open) {
          dialog.showModal();
          this.focusPassword();
          void this.applyChoices();
        } else if (!isAsking && dialog.open) {
          dialog.close();
        }
      });
    });
  }

  protected inputValue(event: Event): string {
    return (event.target as HTMLInputElement).value;
  }

  protected async unlock(): Promise<void> {
    const password = this.password();
    if (password !== '' && !this.isBusy()) {
      await this.run(this.bitwarden.unlock(password));
    }
  }

  protected async unlockWithApp(): Promise<void> {
    if (!this.isBusy()) {
      this.isWaitingForApp.set(true);
      await this.run(this.bitwarden.unlockWithApp());
    }
  }

  /** Gives up on the attempt in progress, to type the password instead. */
  protected stopAttempt(): void {
    void this.attempt()?.cancel();
    this.attempt.set(null);
    this.isWaitingForApp.set(false);
    this.focusPassword();
  }

  protected cancel(): void {
    this.stopAttempt();
    this.bitwarden.answer(false);
  }

  /** Starts with the app when it unlocked the vault the last time. */
  private async applyChoices(): Promise<void> {
    const asked = this.bitwarden.isAsking();
    try {
      const status = await this.bitwarden.status();
      this.note.set(
        KEEP_UNLOCKED_OPTIONS.find((option) => option.value === status.KeepUnlocked)?.note ?? '',
      );
      if (
        status.UnlocksWithApp &&
        this.bitwarden.isAsking() === asked &&
        this.password() === '' &&
        this.errorMessage() === null
      ) {
        await this.unlockWithApp();
      }
    } catch (error) {
      this.errorMessage.set(describeVaultError(error));
    }
  }

  private async run(attempt: CancellablePromise<void>): Promise<void> {
    this.attempt.set(attempt);
    this.errorMessage.set(null);
    let failure: string | null = null;
    try {
      await attempt;
    } catch (error) {
      failure = describeVaultError(error);
    }
    // Given up meanwhile: another attempt or nobody waits for this one.
    if (this.attempt() !== attempt) {
      if (failure === null) {
        // It succeeded too late to be cancelled.
        void this.bitwarden.endUse();
      }
      return;
    }
    this.attempt.set(null);
    this.isWaitingForApp.set(false);
    if (failure === null) {
      this.bitwarden.answer(true);
    } else {
      this.errorMessage.set(failure);
      this.focusPassword();
    }
  }

  private focusPassword(): void {
    setTimeout(() => this.input()?.nativeElement.focus());
  }
}
