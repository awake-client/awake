import { Bitwarden, isVaultLocked } from './bitwarden';

const LOCKED = new Error(
  'read the secret token from bitwarden://x/password: bitwarden: the vault is locked, unlock it in Settings',
);

describe('Bitwarden', () => {
  it('recognizes a locked vault', () => {
    expect(isVaultLocked(LOCKED)).toBe(true);
    expect(isVaultLocked('connection refused')).toBe(false);
  });

  it('tries again once the vault is unlocked', async () => {
    const bitwarden = new Bitwarden();
    let attempts = 0;
    const result = bitwarden.withVault(async () => {
      attempts++;
      if (attempts === 1) {
        throw LOCKED;
      }
      return 'sent';
    });
    await Promise.resolve();
    await Promise.resolve();
    expect(bitwarden.isAsking()).not.toBeNull();

    bitwarden.answer(true);
    expect(await result).toBe('sent');
    expect(attempts).toBe(2);
  });

  it('keeps the error when the user cancels', async () => {
    const bitwarden = new Bitwarden();
    const result = bitwarden.withVault(() => Promise.reject(LOCKED));
    const expectation = expect(result).rejects.toBe(LOCKED);
    await Promise.resolve();
    await Promise.resolve();
    bitwarden.answer(false);
    await expectation;
  });

  it('does not ask for other errors', async () => {
    const bitwarden = new Bitwarden();
    await expect(bitwarden.withVault(() => Promise.reject('offline'))).rejects.toBe('offline');
    expect(bitwarden.isAsking()).toBeNull();
  });
});
