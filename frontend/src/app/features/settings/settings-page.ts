import {
  Component,
  ElementRef,
  afterNextRender,
  computed,
  inject,
  output,
  signal,
} from '@angular/core';
import { translate } from '@core/translations';
import { Icon } from '@shared/icon';
import { AppearanceSettings } from './appearance-settings';
import { BitwardenSettings } from './bitwarden-settings';
import { EditorSettings } from './editor-settings';
import { RequestSettings } from './request-settings';
import { SETTINGS_GROUPS, SETTINGS_SECTIONS, SettingsSection } from './settings-sections';

/**
 * Settings of this computer, as a page over the whole window under the title
 * bar: categories on the left, the chosen one on the right. Choices apply at
 * once.
 */
@Component({
  selector: 'app-settings-page',
  imports: [Icon, AppearanceSettings, BitwardenSettings, EditorSettings, RequestSettings],
  host: {
    role: 'dialog',
    '[attr.aria-label]': 'label',
    '(document:keydown.escape)': 'closeOnEscape($event)',
  },
  templateUrl: './settings-page.html',
  styleUrl: './settings-page.css',
})
export class SettingsPage {
  readonly closed = output<void>();
  protected readonly label = translate('Settings');
  protected readonly groups = SETTINGS_GROUPS;
  protected readonly current = signal<SettingsSection>('appearance');
  protected readonly section = computed(
    () =>
      SETTINGS_SECTIONS.find((section) => section.identifier === this.current()) ??
      SETTINGS_SECTIONS[0],
  );

  constructor() {
    const host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
    afterNextRender(() => host.querySelector<HTMLElement>('[aria-current="page"]')?.focus());
  }

  /** Escape closes the page, unless a dialog opened over it uses the key. */
  protected closeOnEscape(event: Event): void {
    if (!event.defaultPrevented && !document.querySelector('dialog[open]')) {
      this.closed.emit();
    }
  }
}
