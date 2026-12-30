import { TestBed } from '@angular/core/testing';
import { SettingsPage } from './settings-page';
import { SETTINGS_SECTIONS } from './settings-sections';

function render() {
  const fixture = TestBed.createComponent(SettingsPage);
  let closings = 0;
  fixture.componentInstance.closed.subscribe(() => closings++);
  fixture.detectChanges();
  const element = fixture.nativeElement as HTMLElement;
  return { fixture, element, closings: () => closings };
}

function pressEscape(): void {
  document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
}

describe('SettingsPage', () => {
  it('shows one category at a time', () => {
    const { fixture, element } = render();
    const categories = element.querySelectorAll<HTMLButtonElement>('.category');
    expect(categories.length).toBe(SETTINGS_SECTIONS.length);
    expect(element.querySelector('app-appearance-settings')).not.toBeNull();

    categories[1].click();
    fixture.detectChanges();
    expect(element.querySelector('h2')?.textContent).toBe('Request editor');
    expect(element.querySelector('app-appearance-settings')).toBeNull();
    expect(element.querySelector('app-editor-settings')).not.toBeNull();
  });

  it('closes on Escape, unless a dialog is open over it', () => {
    const { closings } = render();
    const dialog = document.createElement('dialog');
    dialog.setAttribute('open', '');
    document.body.append(dialog);
    pressEscape();
    expect(closings()).toBe(0);

    dialog.remove();
    pressEscape();
    expect(closings()).toBe(1);
  });
});
