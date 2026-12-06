import { Component, ElementRef, inject, signal, viewChild } from '@angular/core';
import * as HTTPClientService from '@bindings/github.com/awake-client/awake/src/features/httpclient/service';
import { Settings as RequestSettings } from '@bindings/github.com/awake-client/awake/src/features/httpclient/models';
import { LayoutStore } from '@core/layout-store';
import { THEMES, ThemeStore } from '@core/theme-store';
import { Icon } from '@shared/icon';

/** Bounds of the timeout, as the backend checks them. */
const MINIMUM_TIMEOUT_SECONDS = 1;
const MAXIMUM_TIMEOUT_SECONDS = 3600;

const THEME_GROUPS = [
  { label: 'Light', themes: THEMES.filter((theme) => theme.scheme === 'light') },
  { label: 'Dark', themes: THEMES.filter((theme) => theme.scheme === 'dark') },
];

/**
 * Settings of this computer: the theme, picked from previews, the layout of
 * the request editor, and how requests are sent (timeout and certificates).
 * The gear button opens them in a modal dialog, which has the room the
 * sidebar footer lacks. Choices apply at once.
 */
@Component({
  selector: 'app-settings-dialog',
  imports: [Icon],
  templateUrl: './settings-dialog.html',
  styleUrl: './settings-dialog.css',
})
export class SettingsDialog {
  protected readonly layout = inject(LayoutStore);
  protected readonly theme = inject(ThemeStore);
  private readonly dialog = viewChild.required<ElementRef<HTMLDialogElement>>('dialog');
  protected readonly isOpen = signal(false);
  protected readonly themeGroups = THEME_GROUPS;
  protected readonly minimumTimeout = MINIMUM_TIMEOUT_SECONDS;
  protected readonly maximumTimeout = MAXIMUM_TIMEOUT_SECONDS;

  /** How requests are sent, kept by the backend; null until loaded. */
  protected readonly requestSettings = signal<RequestSettings | null>(null);
  protected readonly requestError = signal<string | null>(null);

  protected open(): void {
    this.isOpen.set(true);
    this.dialog().nativeElement.showModal();
    void this.loadRequestSettings();
  }

  protected setTimeoutSeconds(event: Event): void {
    const input = event.target as HTMLInputElement;
    const current = this.requestSettings();
    const seconds = Number(input.value);
    if (!current) {
      return;
    }
    if (
      !Number.isInteger(seconds) ||
      seconds < MINIMUM_TIMEOUT_SECONDS ||
      seconds > MAXIMUM_TIMEOUT_SECONDS
    ) {
      // Puts the saved value back rather than keeping one that was not applied.
      input.value = String(current.TimeoutSeconds);
      this.requestError.set(
        `The timeout must be a whole number between ${MINIMUM_TIMEOUT_SECONDS} and ${MAXIMUM_TIMEOUT_SECONDS} seconds.`,
      );
      return;
    }
    void this.saveRequestSettings({ ...current, TimeoutSeconds: seconds });
  }

  protected setVerifyCertificates(verify: boolean): void {
    const current = this.requestSettings();
    if (current) {
      void this.saveRequestSettings({ ...current, VerifyCertificates: verify });
    }
  }

  private async loadRequestSettings(): Promise<void> {
    this.requestError.set(null);
    try {
      this.requestSettings.set(await HTTPClientService.Settings());
    } catch (error) {
      this.requestError.set(`Could not read the request settings: ${String(error)}`);
    }
  }

  private async saveRequestSettings(settings: RequestSettings): Promise<void> {
    const previous = this.requestSettings();
    this.requestSettings.set(settings);
    this.requestError.set(null);
    try {
      await HTTPClientService.SetSettings(settings);
    } catch (error) {
      this.requestSettings.set(previous);
      this.requestError.set(`Could not save the request settings: ${String(error)}`);
    }
  }

  protected close(): void {
    this.dialog().nativeElement.close();
  }

  protected closeOnBackdrop(event: MouseEvent): void {
    if (event.target === this.dialog().nativeElement) {
      this.close();
    }
  }
}
