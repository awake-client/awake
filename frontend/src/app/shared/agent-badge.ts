import { Component, computed, input } from '@angular/core';
import { Icon } from './icon';
import { translate } from '@core/translations';

/** Marks a request sent by a coding agent through the MCP server. */
@Component({
  selector: 'app-agent-badge',
  imports: [Icon],
  host: { '[title]': 'title()' },
  template: `<app-icon name="sparkles" [size]="11" /><span class="name">{{ name() }}</span>`,
  styles: `
    :host {
      display: inline-flex;
      align-items: center;
      flex: 0 1 auto;
      gap: 4px;
      min-width: 0;
      max-width: 160px;
      padding: 0 7px;
      border: 1px solid var(--color-accent-border);
      border-radius: 999px;
      background: var(--color-accent-soft);
      color: var(--color-accent-strong);
      font-size: var(--text-xs);
      font-weight: 500;
      line-height: 17px;
    }
    .name {
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
    }
  `,
})
export class AgentBadge {
  readonly name = input.required<string>();
  protected readonly title = computed(() =>
    translate('Sent by the agent {name}', { name: this.name() }),
  );
}
