import { Component, inject } from '@angular/core';
import { THEMES, ThemeStore } from '@core/theme-store';
import { Icon } from '@shared/icon';
import { LanguageSelect } from '@shared/language-select';
import { translate } from '@core/translations';

/** The language, and the theme picked from previews. */
@Component({
  selector: 'app-appearance-settings',
  imports: [LanguageSelect, Icon],
  templateUrl: './appearance-settings.html',
  styleUrl: './appearance-settings.css',
})
export class AppearanceSettings {
  protected readonly theme = inject(ThemeStore);
  protected readonly themeGroups = [
    { label: translate('Light'), themes: THEMES.filter((theme) => theme.scheme === 'light') },
    { label: translate('Dark'), themes: THEMES.filter((theme) => theme.scheme === 'dark') },
  ];
}
