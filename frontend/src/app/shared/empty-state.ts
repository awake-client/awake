import { Component, input } from '@angular/core';
import { Icon, IconName } from './icon';

/**
 * Tells that a panel has nothing to show yet, centered in the room it has: an
 * icon, a heading, then a hint in a paragraph and the button to start with.
 */
@Component({
  selector: 'app-empty-state',
  imports: [Icon],
  template: `
    <span class="badge" aria-hidden="true"><app-icon [name]="icon()" [size]="22" /></span>
    <h3>{{ heading() }}</h3>
    <div class="content"><ng-content /></div>
  `,
  styles: `
    :host {
      display: flex;
      flex: 1 0 auto;
      flex-direction: column;
      align-items: center;
      justify-content: center;
      gap: 8px;
      padding: 24px;
      text-align: center;
    }
    .badge {
      display: inline-flex;
      align-items: center;
      justify-content: center;
      width: 48px;
      height: 48px;
      border-radius: 50%;
      background: var(--color-accent-soft);
      color: var(--color-accent);
    }
    h3 {
      margin: 4px 0 0;
      color: var(--color-text-strong);
      font-size: var(--text-md);
      font-weight: 600;
    }
    .content {
      display: flex;
      flex-direction: column;
      align-items: center;
      gap: 14px;
      max-width: 44ch;
      color: var(--color-text-muted);
      font-size: var(--text-base);
      line-height: 1.5;
    }
  `,
})
export class EmptyState {
  readonly icon = input.required<IconName>();
  readonly heading = input.required<string>();
}
