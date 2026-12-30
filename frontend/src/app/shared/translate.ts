import { Pipe, PipeTransform } from '@angular/core';
import { translate } from '@core/translations';

/**
 * Translates a text written in a binding, such as
 * `[title]="open() ? ('Hide' | translate) : ('Show' | translate)"`. It only
 * takes literals, which `npm run translations` collects; plain text and
 * attributes use `i18n`.
 */
@Pipe({ name: 'translate' })
export class Translate implements PipeTransform {
  transform(text: string, values?: Record<string, string | number>): string {
    return translate(text, values);
  }
}
