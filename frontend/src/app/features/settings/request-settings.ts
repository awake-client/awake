import { Component, signal } from '@angular/core';
import * as HTTPClientService from '@bindings/github.com/awake-client/awake/src/features/httpclient/service';
import { Settings } from '@bindings/github.com/awake-client/awake/src/features/httpclient/models';
import { Icon } from '@shared/icon';
import { translate } from '@core/translations';

/** Bounds of the timeout, as the backend checks them. */
const MINIMUM_TIMEOUT_SECONDS = 1;
const MAXIMUM_TIMEOUT_SECONDS = 3600;

/** How requests are sent: timeout and certificates, kept by the backend. */
@Component({
  selector: 'app-request-settings',
  imports: [Icon],
  templateUrl: './request-settings.html',
  styleUrls: ['./settings-rows.css', './request-settings.css'],
})
export class RequestSettings {
  protected readonly minimumTimeout = MINIMUM_TIMEOUT_SECONDS;
  protected readonly maximumTimeout = MAXIMUM_TIMEOUT_SECONDS;
  /** Null until loaded. */
  protected readonly settings = signal<Settings | null>(null);
  protected readonly errorMessage = signal<string | null>(null);

  constructor() {
    void this.load();
  }

  protected setTimeoutSeconds(event: Event): void {
    const input = event.target as HTMLInputElement;
    const current = this.settings();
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
      this.errorMessage.set(
        translate('The timeout must be a whole number between {minimum} and {maximum} seconds.', {
          minimum: MINIMUM_TIMEOUT_SECONDS,
          maximum: MAXIMUM_TIMEOUT_SECONDS,
        }),
      );
      return;
    }
    void this.save({ ...current, TimeoutSeconds: seconds });
  }

  protected setVerifyCertificates(verify: boolean): void {
    const current = this.settings();
    if (current) {
      void this.save({ ...current, VerifyCertificates: verify });
    }
  }

  private async load(): Promise<void> {
    try {
      this.settings.set(await HTTPClientService.Settings());
    } catch (error) {
      this.errorMessage.set(
        translate('Could not read the request settings: {error}', { error: String(error) }),
      );
    }
  }

  private async save(settings: Settings): Promise<void> {
    const previous = this.settings();
    this.settings.set(settings);
    this.errorMessage.set(null);
    try {
      await HTTPClientService.SetSettings(settings);
    } catch (error) {
      this.settings.set(previous);
      this.errorMessage.set(
        translate('Could not save the request settings: {error}', { error: String(error) }),
      );
    }
  }
}
