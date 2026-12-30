import {
  Component,
  DestroyRef,
  ElementRef,
  Injector,
  afterNextRender,
  computed,
  inject,
  input,
  output,
  signal,
  viewChild,
} from '@angular/core';
import { Icon } from './icon';
import { Translate } from './translate';
import { translate } from '@core/translations';
import { isRightToLeft } from '@core/language';

/** One choice of a select. */
export interface SelectOption {
  value: string;
  label: string;
  /** Secondary text, such as the raw value written to the file. */
  hint?: string;
  /** How many items the choice holds, at the end of its row. */
  count?: number;
}

/** Where the popup opens: under the trigger, or above it near the bottom. */
interface Position {
  top: number | null;
  bottom: number | null;
  left: number;
  width: number;
}

const OPTION_HEIGHT = 30;
const MAXIMUM_LIST_HEIGHT = 260;
const SEARCH_HEIGHT = 37;
/** Keeps the names readable when the trigger is narrow. */
const MINIMUM_SEARCHABLE_WIDTH = 240;

let nextId = 0;

/** Keeps the options whose label or hint holds every word of the query. */
export function matchingOptions(options: SelectOption[], query: string): SelectOption[] {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean);
  return options.filter((option) => {
    const text = `${option.label} ${option.hint ?? ''}`.toLowerCase();
    return words.every((word) => text.includes(word));
  });
}

/**
 * A dropdown drawn by the application instead of the native select, so it
 * follows the theme. It is keyboard accessible: arrows move, Enter or Space
 * choose, Escape closes. A value outside the options is shown as invalid.
 * With `searchable`, for lists that grow, a field above the options filters
 * them. Do not wrap it in a label element: a click on an option would reach
 * the trigger again.
 */
@Component({
  selector: 'app-select',
  imports: [Translate, Icon],
  host: {
    '(document:mousedown)': 'closeOutside($event)',
    '(window:resize)': 'close()',
  },
  template: `
    <button
      #trigger
      type="button"
      class="trigger"
      [disabled]="disabled()"
      [class.open]="isOpen()"
      [class.invalid]="!selected() && value() !== ''"
      role="combobox"
      aria-haspopup="listbox"
      [attr.aria-expanded]="isOpen()"
      [attr.aria-controls]="listId"
      [attr.aria-label]="ariaLabel() || null"
      [attr.aria-activedescendant]="isOpen() && !searchable() ? optionId(activeIndex()) : null"
      (click)="toggle()"
      (keydown)="onKeydown($event)"
    >
      @if (selected(); as option) {
        <span class="label">{{ option.label }}</span>
        @if (option.hint) {
          <span class="hint">{{ option.hint }}</span>
        }
      } @else if (value() !== '') {
        <span class="label">{{ value() }}</span>
        <span i18n class="hint">not accepted</span>
      } @else {
        <span class="label placeholder">{{ placeholder() }}</span>
      }
      <app-icon class="chevron" name="chevron-down" [size]="13" />
    </button>
    @if (isOpen()) {
      <div
        class="popup"
        [class.searchable]="searchable()"
        [style.top.px]="position().top"
        [style.bottom.px]="position().bottom"
        [style.left.px]="position().left"
        [style.min-width.px]="position().width"
        [style.width.px]="searchable() ? position().width : null"
      >
        @if (searchable()) {
          <div class="search">
            <app-icon name="search" [size]="13" />
            <input
              #search
              type="text"
              role="combobox"
              i18n-placeholder
              placeholder="Search"
              autocomplete="off"
              spellcheck="false"
              aria-expanded="true"
              aria-autocomplete="list"
              [attr.aria-label]="
                ariaLabel()
                  ? ('Search: {name}' | translate: { name: ariaLabel() })
                  : ('Search' | translate)
              "
              [attr.aria-controls]="listId"
              [attr.aria-activedescendant]="shown().length > 0 ? optionId(activeIndex()) : null"
              [value]="query()"
              (input)="filter(search.value)"
              (keydown)="onKeydown($event)"
            />
          </div>
        }
        <ul
          class="list"
          role="listbox"
          [id]="listId"
          [attr.aria-label]="ariaLabel() || null"
          (mousedown)="$event.preventDefault()"
        >
          @for (option of shown(); track option.value; let index = $index) {
            <li
              role="option"
              [id]="optionId(index)"
              class="option"
              [class.active]="index === activeIndex()"
              [class.selected]="option.value === value()"
              [attr.aria-selected]="option.value === value()"
              [title]="searchable() ? option.label : ''"
              (mouseenter)="activeIndex.set(index)"
              (click)="choose(option)"
            >
              <app-icon class="check" name="check" [size]="13" />
              <span class="label">{{ option.label }}</span>
              @if (option.hint) {
                <span class="hint">{{ option.hint }}</span>
              }
              @if (option.count !== undefined) {
                <span class="count" [class.zero]="option.count === 0">{{ option.count }}</span>
              }
            </li>
          }
        </ul>
        @if (shown().length === 0) {
          <p i18n class="none" role="status">Nothing matches.</p>
        }
      </div>
    }
  `,
  styles: `
    :host {
      display: block;
      min-width: 0;
    }
    .trigger {
      display: flex;
      align-items: center;
      gap: 8px;
      width: 100%;
      min-height: 33px;
      padding: 0 9px;
      border: 1px solid var(--color-border);
      border-radius: var(--radius-sm);
      background: var(--color-background);
      color: var(--color-text-strong);
      font-size: var(--text-base);
      text-align: start;
      cursor: pointer;
    }
    .trigger:disabled {
      opacity: 0.55;
      cursor: default;
    }
    .trigger:hover:not(:disabled) {
      border-color: var(--color-border-strong);
    }
    .trigger:focus-visible,
    .trigger.open {
      outline: none;
      border-color: var(--color-accent);
    }
    .trigger.invalid {
      border-color: var(--color-danger);
    }
    .trigger.invalid .hint {
      color: var(--color-danger);
    }
    .label {
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
    }
    .placeholder {
      color: var(--color-text-subtle);
    }
    .hint {
      flex: 0 1 auto;
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
      font-family: var(--font-mono);
      font-size: var(--text-sm);
      color: var(--color-text-subtle);
    }
    .chevron {
      margin-inline-start: auto;
      flex: 0 0 auto;
      color: var(--color-text-muted);
      transition: transform 120ms ease;
    }
    .trigger.open .chevron {
      transform: rotate(180deg);
    }
    .popup {
      position: fixed;
      z-index: 1000;
      overflow: hidden;
      border-radius: var(--radius-lg);
      background: var(--color-surface-raised);
      box-shadow: var(--shadow-raised);
    }
    .list {
      max-height: 260px;
      margin: 0;
      padding: 5px;
      overflow: auto;
      list-style: none;
    }
    .list:empty {
      display: none;
    }
    .search {
      display: flex;
      align-items: center;
      gap: 8px;
      height: 36px;
      padding: 0 13px;
      border-bottom: 1px solid var(--color-border);
      color: var(--color-text-muted);
    }
    .search input {
      flex: 1;
      min-width: 0;
      height: 100%;
      padding: 0;
      border: none;
      outline: none;
      background: transparent;
      color: var(--color-text-strong);
      font-size: var(--text-base);
    }
    .none {
      margin: 0;
      padding: 11px 13px;
      color: var(--color-text-muted);
      font-size: var(--text-base);
    }
    .option {
      display: flex;
      align-items: center;
      gap: 8px;
      height: 30px;
      padding-block: 0;
      padding-inline: 8px 10px;
      border-radius: var(--radius-md);
      color: var(--color-text);
      font-size: var(--text-base);
      cursor: pointer;
    }
    .option.active {
      background: var(--color-active);
    }
    .option .check {
      flex: 0 0 auto;
      visibility: hidden;
      color: var(--color-accent);
    }
    .option.selected {
      color: var(--color-text-strong);
      font-weight: 500;
    }
    .option.selected .check {
      visibility: visible;
    }
    .option .hint {
      margin-inline-start: auto;
      padding-inline-start: 16px;
    }
    .option .count {
      flex: 0 0 auto;
      min-width: 20px;
      margin-inline-start: auto;
      color: var(--color-text-muted);
      font-size: var(--text-sm);
      font-variant-numeric: tabular-nums;
      text-align: end;
    }
    .option .hint + .count {
      margin-inline-start: 0;
    }
    .option .count.zero {
      color: var(--color-text-subtle);
    }
  `,
})
export class Select {
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly injector = inject(Injector);
  private readonly searchField = viewChild<ElementRef<HTMLInputElement>>('search');

  readonly options = input.required<SelectOption[]>();
  readonly value = input('');
  readonly placeholder = input(translate('Choose…'));
  readonly ariaLabel = input('');
  readonly searchable = input(false);
  readonly disabled = input(false);
  readonly valueChange = output<string>();

  protected readonly listId = `app-select-${nextId++}`;
  protected readonly isOpen = signal(false);
  protected readonly activeIndex = signal(0);
  protected readonly position = signal<Position>({ top: 0, bottom: null, left: 0, width: 0 });
  protected readonly query = signal('');
  protected readonly shown = computed(() => matchingOptions(this.options(), this.query()));
  protected readonly selected = computed(
    () => this.options().find((option) => option.value === this.value()) ?? null,
  );

  /** Closes the list when anything but the list itself scrolls. */
  private readonly onScroll = (event: Event): void => {
    if (!this.host.nativeElement.contains(event.target as Node)) {
      this.close();
    }
  };

  constructor() {
    inject(DestroyRef).onDestroy(() => this.close());
  }

  protected optionId(index: number): string {
    return `${this.listId}-${index}`;
  }

  protected toggle(): void {
    if (this.isOpen()) {
      this.close();
    } else {
      this.open();
    }
  }

  protected close(): void {
    this.isOpen.set(false);
    window.removeEventListener('scroll', this.onScroll, true);
  }

  protected choose(option: SelectOption): void {
    this.close();
    this.focusTrigger();
    if (option.value !== this.value()) {
      this.valueChange.emit(option.value);
    }
  }

  protected filter(query: string): void {
    this.query.set(query);
    this.activeIndex.set(0);
  }

  protected onKeydown(event: KeyboardEvent): void {
    const count = this.shown().length;
    const isTyping = event.target instanceof HTMLInputElement;
    switch (event.key) {
      case 'ArrowDown':
      case 'ArrowUp': {
        event.preventDefault();
        if (!this.isOpen()) {
          this.open();
          return;
        }
        if (count > 0) {
          const step = event.key === 'ArrowDown' ? 1 : -1;
          this.activeIndex.update((index) => (index + step + count) % count);
          this.revealActive();
        }
        return;
      }
      case 'Home':
      case 'End':
        if (this.isOpen() && !isTyping && count > 0) {
          event.preventDefault();
          this.activeIndex.set(event.key === 'Home' ? 0 : count - 1);
          this.revealActive();
        }
        return;
      case 'Enter':
      case ' ':
        // Enter also confirms the text of an input method.
        if (event.isComposing || (isTyping && event.key === ' ')) {
          return;
        }
        event.preventDefault();
        if (this.isOpen()) {
          const option = this.shown()[this.activeIndex()];
          if (option) {
            this.choose(option);
          }
        } else {
          this.open();
        }
        return;
      case 'Escape':
        if (this.isOpen()) {
          event.preventDefault();
          event.stopPropagation();
          this.close();
          this.focusTrigger();
        }
        return;
      case 'Tab':
        this.close();
        return;
    }
  }

  protected closeOutside(event: MouseEvent): void {
    if (this.isOpen() && !this.host.nativeElement.contains(event.target as Node)) {
      this.close();
    }
  }

  private trigger(): HTMLButtonElement | null {
    return this.host.nativeElement.querySelector<HTMLButtonElement>('.trigger');
  }

  /** The search field had the focus, and is gone with the popup. */
  private focusTrigger(): void {
    if (this.searchable()) {
      this.trigger()?.focus({ preventScroll: true });
    }
  }

  private revealActive(): void {
    afterNextRender(
      () =>
        document
          .getElementById(this.optionId(this.activeIndex()))
          ?.scrollIntoView?.({ block: 'nearest' }),
      { injector: this.injector },
    );
  }

  private open(): void {
    const rect = this.trigger()?.getBoundingClientRect();
    if (!rect || this.disabled()) {
      return;
    }
    this.query.set('');
    const height =
      Math.min(MAXIMUM_LIST_HEIGHT, this.options().length * OPTION_HEIGHT + 10) +
      (this.searchable() ? SEARCH_HEIGHT : 0);
    const isAbove = rect.bottom + 4 + height > window.innerHeight && rect.top > height + 4;
    const width = this.searchable() ? Math.max(rect.width, MINIMUM_SEARCHABLE_WIDTH) : rect.width;
    const start = isRightToLeft() ? rect.right - width : rect.left;
    this.position.set({
      top: isAbove ? null : rect.bottom + 4,
      // Held by the bottom, it stays against the trigger as the list shrinks.
      bottom: isAbove ? window.innerHeight - rect.top + 4 : null,
      left: Math.max(8, Math.min(start, window.innerWidth - width - 8)),
      width,
    });
    const index = this.options().findIndex((option) => option.value === this.value());
    this.activeIndex.set(Math.max(0, index));
    this.isOpen.set(true);
    window.addEventListener('scroll', this.onScroll, true);
    this.revealActive();
    if (this.searchable()) {
      afterNextRender(() => this.searchField()?.nativeElement.focus({ preventScroll: true }), {
        injector: this.injector,
      });
    }
  }
}
