import { NgTemplateOutlet } from '@angular/common';
import { Component, ElementRef, computed, inject, signal } from '@angular/core';
import { THEMES, Theme, ThemeStore } from '@core/theme-store';
import { Icon, IconName } from '@shared/icon';

const LIGHT_THEMES = THEMES.filter((theme) => theme.scheme === 'light');
const DARK_THEMES = THEMES.filter((theme) => theme.scheme === 'dark');

/**
 * Menu choosing the theme, or the system one. Each theme shows a small
 * preview: its swatch carries `data-theme`, so it reads that theme's tokens.
 */
@Component({
  selector: 'app-theme-picker',
  imports: [Icon, NgTemplateOutlet],
  host: {
    '(document:click)': 'closeOutside($event)',
    '(document:keydown.escape)': 'isOpen.set(false)',
  },
  template: `
    <button
      type="button"
      class="icon-btn"
      [title]="'Theme: ' + currentLabel()"
      aria-label="Theme"
      aria-haspopup="menu"
      [attr.aria-expanded]="isOpen()"
      (click)="isOpen.set(!isOpen())"
    >
      <app-icon [name]="currentIcon()" [size]="14" />
    </button>
    @if (isOpen()) {
      <div class="menu" role="menu">
        <button
          type="button"
          role="menuitemradio"
          class="option"
          [class.selected]="theme.preference() === 'system'"
          [attr.aria-checked]="theme.preference() === 'system'"
          (click)="choose('system')"
        >
          <span class="system-icon"><app-icon name="monitor" [size]="14" /></span>
          <span class="label">System</span>
          @if (theme.preference() === 'system') {
            <app-icon class="check" name="check" [size]="13" />
          }
        </button>
        <p class="menu-title">Light</p>
        @for (option of lightThemes; track option.id) {
          <ng-container *ngTemplateOutlet="item; context: { $implicit: option }" />
        }
        <p class="menu-title">Dark</p>
        @for (option of darkThemes; track option.id) {
          <ng-container *ngTemplateOutlet="item; context: { $implicit: option }" />
        }
      </div>
    }

    <ng-template #item let-option>
      <button
        type="button"
        role="menuitemradio"
        class="option"
        [class.selected]="theme.preference() === option.id"
        [attr.aria-checked]="theme.preference() === option.id"
        (click)="choose(option.id)"
      >
        <span class="swatch" [attr.data-theme]="option.id" aria-hidden="true">
          <span class="swatch-text"></span>
          <span class="swatch-accent"></span>
        </span>
        <span class="label">{{ option.label }}</span>
        @if (theme.preference() === option.id) {
          <app-icon class="check" name="check" [size]="13" />
        }
      </button>
    </ng-template>
  `,
  styles: `
    :host {
      position: relative;
      display: inline-flex;
    }
    .menu {
      position: absolute;
      bottom: calc(100% + 6px);
      right: 0;
      z-index: 50;
      display: flex;
      flex-direction: column;
      min-width: 190px;
      max-height: calc(100vh - 80px);
      overflow-y: auto;
      padding: 5px;
      border-radius: var(--radius-lg);
      background: var(--color-surface-raised);
      box-shadow: var(--shadow-raised);
    }
    .menu-title {
      margin: 8px 8px 4px;
      font-size: var(--text-xs);
      font-weight: 600;
      letter-spacing: 0.06em;
      text-transform: uppercase;
      color: var(--color-text-subtle);
    }
    .option {
      display: flex;
      align-items: center;
      gap: 9px;
      height: 28px;
      padding: 0 8px;
      border: none;
      border-radius: var(--radius-md);
      background: transparent;
      color: var(--color-text);
      font-size: var(--text-base);
      text-align: left;
      cursor: pointer;
    }
    .option:hover {
      background: var(--color-active);
    }
    .option.selected {
      color: var(--color-text-strong);
      font-weight: 500;
    }
    .label {
      flex: 1;
    }
    .check {
      color: var(--color-accent);
    }
    .system-icon {
      display: inline-flex;
      justify-content: center;
      width: 26px;
      color: var(--color-text-muted);
    }
    /* A miniature window: the theme's background, a line of text and its accent. */
    .swatch {
      position: relative;
      flex: 0 0 auto;
      width: 26px;
      height: 18px;
      border-radius: var(--radius-sm);
      background: var(--color-background);
      box-shadow: inset 0 0 0 1px var(--color-border-strong);
      overflow: hidden;
    }
    .swatch-text {
      position: absolute;
      top: 5px;
      left: 4px;
      width: 11px;
      height: 2px;
      border-radius: 1px;
      background: var(--color-text);
    }
    .swatch-accent {
      position: absolute;
      bottom: 4px;
      left: 4px;
      width: 18px;
      height: 4px;
      border-radius: 2px;
      background: var(--color-accent);
    }
  `,
})
export class ThemePicker {
  protected readonly theme = inject(ThemeStore);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  protected readonly isOpen = signal(false);
  protected readonly lightThemes = LIGHT_THEMES;
  protected readonly darkThemes = DARK_THEMES;

  private readonly current = computed<Theme | undefined>(() =>
    THEMES.find((theme) => theme.id === this.theme.preference()),
  );

  protected readonly currentLabel = computed(() => {
    const current = this.current();
    return current ? `${current.label} (${current.scheme})` : 'System';
  });

  protected readonly currentIcon = computed<IconName>(() => {
    const current = this.current();
    if (!current) {
      return 'monitor';
    }
    return current.scheme === 'light' ? 'sun' : 'moon';
  });

  protected choose(preference: string): void {
    this.theme.set(preference);
    this.isOpen.set(false);
  }

  protected closeOutside(event: MouseEvent): void {
    if (this.isOpen() && !this.host.nativeElement.contains(event.target as Node)) {
      this.isOpen.set(false);
    }
  }
}
