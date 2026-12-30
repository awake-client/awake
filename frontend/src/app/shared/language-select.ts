import { Component, inject } from '@angular/core';
import { Confirmation } from '@core/confirmation';
import {
  LANGUAGES,
  LanguagePreference,
  readLanguagePreference,
  resolveLanguage,
  saveLanguagePreference,
} from '@core/language';
import { TabsStore } from '@core/tabs-store';
import { translate } from '@core/translations';
import { Select, SelectOption } from './select';

/**
 * Chooses the language of the interface. Texts are read when the application
 * starts, so a new language reloads it, after a confirmation when requests
 * have unsaved changes.
 */
@Component({
  selector: 'app-language-select',
  imports: [Select],
  template: `
    <app-select
      i18n-ariaLabel
      ariaLabel="Language"
      [options]="options"
      [value]="preference"
      (valueChange)="choose($event)"
    />
  `,
  styles: `
    :host {
      display: block;
      width: 220px;
    }
  `,
})
export class LanguageSelect {
  private readonly tabs = inject(TabsStore);
  private readonly confirmation = inject(Confirmation);

  protected readonly preference = readLanguagePreference();
  protected readonly options: SelectOption[] = [
    {
      value: 'system',
      label: translate('Follow the system'),
      hint: resolveLanguage('system').label,
    },
    ...LANGUAGES.map((language) => ({ value: language.identifier, label: language.label })),
  ];

  protected async choose(value: string): Promise<void> {
    if (value === this.preference) {
      return;
    }
    if (this.tabs.tabs().some((tab) => tab.dirty)) {
      const confirmed = await this.confirmation.ask({
        title: translate('Change the language without saving?'),
        message: translate(
          'Awake reloads to change its language. Your unsaved changes will be lost.',
        ),
        confirmLabel: translate('Discard changes'),
        danger: true,
      });
      if (!confirmed) {
        return;
      }
    }
    saveLanguagePreference(value as LanguagePreference);
    location.reload();
  }
}
