import { Component, LOCALE_ID } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { LANGUAGES, resolveLanguage } from './language';
import { translate, useLanguage } from './translations';

@Component({
  template: `
    <p i18n id="nested">Requests are written into <code>collections/</code>.</p>
    <p i18n id="spaced">Requests executed in this workspace.</p>
    <span i18n id="plural">{count, plural,
      =1 {One request has unsaved changes. Save it before restarting.}
      other {{{ count }} requests have unsaved changes. Save them before restarting.}
    }</span>
  `,
})
class Sample {
  count = 3;
}

const language = (identifier: string) =>
  LANGUAGES.find((candidate) => candidate.identifier === identifier)!;

describe('resolveLanguage', () => {
  it('follows the first language of the computer that Awake speaks', () => {
    expect(resolveLanguage('system', ['de-DE', 'zh-Hans-CN', 'fr']).identifier).toBe('zh');
    expect(resolveLanguage('system', ['de-DE']).identifier).toBe('en');
  });

  it('prefers the chosen language', () => {
    expect(resolveLanguage('ar', ['fr-FR']).identifier).toBe('ar');
  });
});

describe('translations', () => {
  it('keeps the English text and its plurals without a catalogue', () => {
    document.documentElement.lang = 'en';
    expect(translate('Edit {name}', { name: 'Production' })).toBe('Edit Production');
    const text = '{count, plural, =1 {One file} other {{count} files}}';
    expect(translate(text, { count: 1 })).toBe('One file');
    expect(translate(text, { count: 2 })).toBe('2 files');
  });

  it('translates templates and texts in French', async () => {
    await useLanguage(language('fr'));
    TestBed.configureTestingModule({ providers: [{ provide: LOCALE_ID, useValue: 'fr' }] });
    const fixture = TestBed.createComponent(Sample);
    fixture.detectChanges();
    const text = (selector: string) =>
      fixture.nativeElement.querySelector(selector).textContent.trim();

    expect(text('#nested')).toBe('Les requêtes sont écrites dans collections/.');
    expect(text('#spaced')).toBe('Requêtes exécutées dans cet espace de travail.');
    expect(text('#plural')).toContain('3 requêtes ont des modifications');
    expect(translate('Every hour')).toBe('Toutes les heures');
    expect(document.documentElement.lang).toBe('fr');
  });

  it('uses the plural forms of Russian', async () => {
    await useLanguage(language('ru'));
    const text = '{count, plural, =1 {{count} request} other {{count} requests}}';
    const forms = [1, 3, 5].map((count) => translate(text, { count }));
    expect(new Set(forms.map((form) => form.replace(/\d+ /, ''))).size).toBe(3);
  });

  it('turns the document around for Arabic', async () => {
    await useLanguage(language('ar'));
    expect(document.documentElement.dir).toBe('rtl');
  });
});
