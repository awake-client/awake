import { TestBed } from '@angular/core/testing';
import { Select, matchingOptions } from './select';

const OPTIONS = [
  { value: '', label: 'Global' },
  { value: 'tmdb', label: 'TMDB' },
  { value: 'tmdb/movies', label: 'Movies', hint: 'TMDB' },
  { value: 'dogs', label: 'Dogs API' },
];

async function render(searchable: boolean) {
  const fixture = TestBed.createComponent(Select);
  fixture.componentRef.setInput('options', OPTIONS);
  fixture.componentRef.setInput('searchable', searchable);
  const chosen: string[] = [];
  fixture.componentInstance.valueChange.subscribe((value) => chosen.push(value));
  const element = fixture.nativeElement as HTMLElement;
  document.body.append(element);
  await fixture.whenStable();
  const trigger = element.querySelector<HTMLButtonElement>('.trigger')!;
  trigger.click();
  await fixture.whenStable();
  const press = async (target: Element, key: string) => {
    target.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }));
    await fixture.whenStable();
  };
  const labels = () =>
    [...element.querySelectorAll('.option .label')].map((label) => label.textContent);
  return { fixture, element, trigger, chosen, press, labels };
}

describe('matchingOptions', () => {
  it('matches words in any order, in the label or the hint', () => {
    expect(matchingOptions(OPTIONS, 'tmdb mov').map((option) => option.value)).toEqual([
      'tmdb/movies',
    ]);
    expect(matchingOptions(OPTIONS, ' ')).toEqual(OPTIONS);
  });
});

describe('Select', () => {
  it('filters the options and chooses with the keyboard', async () => {
    const { fixture, element, trigger, chosen, press, labels } = await render(true);
    const search = element.querySelector<HTMLInputElement>('.search input')!;
    expect(document.activeElement).toBe(search);

    search.value = 'tmdb';
    search.dispatchEvent(new Event('input'));
    await fixture.whenStable();
    expect(labels()).toEqual(['TMDB', 'Movies']);

    await press(search, 'ArrowDown');
    await press(search, 'Enter');
    expect(chosen).toEqual(['tmdb/movies']);
    expect(element.querySelector('.popup')).toBeNull();
    expect(document.activeElement).toBe(trigger);
  });

  it('chooses nothing when nothing matches', async () => {
    const { fixture, element, chosen, press } = await render(true);
    const search = element.querySelector<HTMLInputElement>('.search input')!;
    search.value = 'absent';
    search.dispatchEvent(new Event('input'));
    await fixture.whenStable();
    expect(element.textContent).toContain('Nothing matches.');
    await press(search, 'ArrowDown');
    await press(search, 'Enter');
    expect(chosen).toEqual([]);
  });

  it('shows the counts, zero included', async () => {
    const { fixture, element } = await render(true);
    expect(element.querySelector('.count')).toBeNull();
    fixture.componentRef.setInput('options', [
      { value: '', label: 'Global', count: 2 },
      { value: 'dogs', label: 'Dogs API', count: 0 },
    ]);
    await fixture.whenStable();
    const counts = [...element.querySelectorAll('.count')].map((count) => count.textContent);
    expect(counts).toEqual(['2', '0']);
  });

  it('keeps working without a search field', async () => {
    const { element, trigger, chosen, press, labels } = await render(false);
    expect(element.querySelector('.search')).toBeNull();
    expect(labels().length).toBe(OPTIONS.length);
    await press(trigger, 'End');
    await press(trigger, ' ');
    expect(chosen).toEqual(['dogs']);
  });
});
