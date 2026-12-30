import { Component, computed, input, output, signal } from '@angular/core';
import { EmptyState } from './empty-state';
import { Icon } from './icon';
import { MarkdownView } from './markdown-view';
import { translate } from '@core/translations';

type DocumentationMode = 'write' | 'preview';

/**
 * Edits a Markdown documentation and previews it. Written documentation opens
 * as a preview; an empty one opens for writing. Double click the preview to
 * edit it.
 */
@Component({
  selector: 'app-documentation-editor',
  imports: [EmptyState, Icon, MarkdownView],
  template: `
    <div class="header">
      <span class="field-label">{{ label() }}</span>
      <div class="segmented" role="tablist" i18n-aria-label aria-label="Documentation mode">
        <button
          i18n
          type="button"
          role="tab"
          [class.selected]="mode() === 'write'"
          [attr.aria-selected]="mode() === 'write'"
          (click)="chosenMode.set('write')"
        >
          Write
        </button>
        <button
          i18n
          type="button"
          role="tab"
          [class.selected]="mode() === 'preview'"
          [attr.aria-selected]="mode() === 'preview'"
          (click)="chosenMode.set('preview')"
        >
          Preview
        </button>
      </div>
    </div>

    @if (mode() === 'write') {
      <textarea
        class="input editor"
        [value]="value()"
        (input)="write($event)"
        [placeholder]="placeholder()"
        i18n-aria-label
        aria-label="Documentation in Markdown"
      ></textarea>
      <span i18n class="field-hint"
        >Markdown: headings, lists, links, code, quotes and tables.</span
      >
    } @else {
      <div
        class="preview"
        i18n-title
        title="Double click to edit"
        (dblclick)="chosenMode.set('write')"
      >
        @if (value().trim()) {
          <app-markdown-view [source]="value()" />
        } @else {
          <app-empty-state icon="file" i18n-heading heading="Nothing documented yet">
            <button type="button" class="btn btn-sm" (click)="chosenMode.set('write')">
              <app-icon name="pencil" [size]="14" />
              <ng-container i18n>Write</ng-container>
            </button>
          </app-empty-state>
        }
      </div>
    }
  `,
  styleUrl: './documentation-editor.css',
})
export class DocumentationEditor {
  readonly value = input.required<string>();
  readonly label = input(translate('Documentation'));
  readonly placeholder = input('');
  readonly valueChange = output<string>();

  /** The mode picked by the person, if any; otherwise it follows the content. */
  protected readonly chosenMode = signal<DocumentationMode | null>(null);
  protected readonly mode = computed<DocumentationMode>(
    () => this.chosenMode() ?? (this.value().trim() ? 'preview' : 'write'),
  );

  protected write(event: Event): void {
    this.chosenMode.set('write');
    this.valueChange.emit((event.target as HTMLTextAreaElement).value);
  }
}
