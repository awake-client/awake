import { TestBed } from '@angular/core/testing';
import { CancellablePromise } from '@wailsio/runtime';
import { Bitwarden } from '@core/bitwarden';
import { BitwardenDialog } from './bitwarden-dialog';
import { BitwardenPicker } from './bitwarden-picker';

const REFERENCE = 'bitwarden://3f1b2c4d-0000-4000-8000-000000000001/password';

function setup(unlocksWithApp = false) {
  // jsdom has no modal dialogs.
  HTMLDialogElement.prototype.showModal = function () {
    this.setAttribute('open', '');
  };
  HTMLDialogElement.prototype.close = function () {
    this.removeAttribute('open');
  };
  const bitwarden = TestBed.inject(Bitwarden);
  const status = { Installed: true, Unlocked: false, KeepUnlocked: 'one-use' };
  vi.spyOn(bitwarden, 'status').mockResolvedValue({
    ...status,
    UnlocksWithApp: unlocksWithApp,
  } as Awaited<ReturnType<Bitwarden['status']>>);
  return bitwarden;
}

function button(element: HTMLElement, text: string): HTMLButtonElement {
  const found = [...element.querySelectorAll('button')].find((entry) =>
    entry.textContent?.includes(text),
  );
  if (!found) {
    throw new Error(`no button ${text} in ${element.textContent}`);
  }
  return found;
}

describe('BitwardenDialog', () => {
  it('unlocks with the password and reports a wrong one', async () => {
    const bitwarden = setup();
    const unlock = vi
      .spyOn(bitwarden, 'unlock')
      .mockImplementationOnce(() =>
        CancellablePromise.reject(new Error('bitwarden: wrong password')),
      )
      .mockReturnValueOnce(CancellablePromise.resolve());
    const fixture = TestBed.createComponent(BitwardenDialog);
    const element = fixture.nativeElement as HTMLElement;
    const answer = bitwarden.ask();
    await fixture.whenStable();

    const submit = async (password: string) => {
      const input = element.querySelector('input')!;
      input.value = password;
      input.dispatchEvent(new Event('input'));
      await fixture.whenStable();
      button(element, 'Unlock').click();
    };
    await submit(' typo ');
    await vi.waitFor(() =>
      expect(element.querySelector('.error')?.textContent).toBe('Wrong password.'),
    );
    await submit('master');
    expect(await answer).toBe(true);
    expect(unlock.mock.calls).toEqual([[' typo '], ['master']]);
  });

  it('starts with the app when it worked last, and can give it up', async () => {
    const bitwarden = setup(true);
    const pending = CancellablePromise.withResolvers<void>();
    const cancel = vi.spyOn(pending.promise, 'cancel');
    vi.spyOn(bitwarden, 'unlockWithApp').mockReturnValue(pending.promise);
    const fixture = TestBed.createComponent(BitwardenDialog);
    const element = fixture.nativeElement as HTMLElement;
    void bitwarden.ask();
    await vi.waitFor(() => expect(element.textContent).toContain('Approve in the Bitwarden app'));

    button(element, 'Use the password').click();
    await fixture.whenStable();
    expect(cancel).toHaveBeenCalled();
    expect(element.querySelector('input')).not.toBeNull();
    expect(element.querySelector('.error')).toBeNull();
    expect(bitwarden.isAsking()).not.toBeNull();
    bitwarden.answer(false);
  });
});

describe('BitwardenPicker', () => {
  it('returns the reference and the name of the value', async () => {
    const bitwarden = setup();
    vi.spyOn(bitwarden, 'items').mockResolvedValue([
      {
        ID: '1',
        Name: 'Payment API',
        Username: 'ada',
        Values: [{ Label: 'Password', Reference: REFERENCE }],
      },
    ]);
    const fixture = TestBed.createComponent(BitwardenPicker);
    const element = fixture.nativeElement as HTMLElement;
    const chosen = bitwarden.choose();
    await vi.waitFor(() => expect(element.textContent).toContain('Payment API'));
    button(element, 'Payment API').click();
    await fixture.whenStable();
    button(element, 'Password').click();
    expect(await chosen).toEqual({ reference: REFERENCE, label: 'Payment API · Password' });
  });

  it('accepts a pasted reference even when the vault cannot be read', async () => {
    const bitwarden = setup();
    vi.spyOn(bitwarden, 'items').mockRejectedValue(new Error('bitwarden: the vault is locked'));
    const fixture = TestBed.createComponent(BitwardenPicker);
    const element = fixture.nativeElement as HTMLElement;
    const chosen = bitwarden.choose();
    await vi.waitFor(() => expect(element.textContent).toContain('The vault is locked.'));
    const input = element.querySelector<HTMLInputElement>('.paste input')!;
    input.value = ` ${REFERENCE} `;
    input.dispatchEvent(new Event('input'));
    await fixture.whenStable();
    button(element, 'Use').click();
    expect(await chosen).toEqual({ reference: REFERENCE, label: '' });
  });
});
