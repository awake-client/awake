import { Bitwarden, describeVaultError, isVaultLocked } from './bitwarden';

const LOCKED = new Error(
  'read the secret token from bitwarden://x/password: bitwarden: the vault is locked, try again to unlock it',
);

function setup() {
  const bitwarden = new Bitwarden();
  const endUse = vi.spyOn(bitwarden, 'endUse').mockResolvedValue();
  return { bitwarden, endUse };
}

describe('Bitwarden', () => {
  it('recognizes and describes a locked vault', () => {
    expect(isVaultLocked(LOCKED)).toBe(true);
    expect(isVaultLocked('connection refused')).toBe(false);
    expect(describeVaultError(LOCKED)).toBe('The vault is locked, try again to unlock it.');
  });

  it('tries again once the vault is unlocked, then ends the use', async () => {
    const { bitwarden, endUse } = setup();
    let attempts = 0;
    const result = bitwarden.withVault(async () => {
      attempts++;
      if (attempts === 1) {
        throw LOCKED;
      }
      expect(endUse).not.toHaveBeenCalled();
      return 'sent';
    });
    await vi.waitFor(() => expect(bitwarden.isAsking()).not.toBeNull());

    bitwarden.answer(true);
    expect(await result).toBe('sent');
    expect(attempts).toBe(2);
    expect(endUse).toHaveBeenCalledTimes(1);
  });

  it('ends the use when the operation fails', async () => {
    const { bitwarden, endUse } = setup();
    let error: unknown = LOCKED;
    const result = bitwarden.withVault(() => Promise.reject(error));
    const expectation = expect(result).rejects.toBe('offline');
    await vi.waitFor(() => expect(bitwarden.isAsking()).not.toBeNull());
    error = 'offline';
    bitwarden.answer(true);
    await expectation;
    expect(endUse).toHaveBeenCalledTimes(1);
  });

  it('keeps the error when the user cancels', async () => {
    const { bitwarden, endUse } = setup();
    const expectation = expect(bitwarden.withVault(() => Promise.reject(LOCKED))).rejects.toBe(
      LOCKED,
    );
    await vi.waitFor(() => expect(bitwarden.isAsking()).not.toBeNull());
    bitwarden.answer(false);
    await expectation;
    expect(endUse).not.toHaveBeenCalled();
  });

  it('does not ask for other errors', async () => {
    const { bitwarden } = setup();
    await expect(bitwarden.withVault(() => Promise.reject('offline'))).rejects.toBe('offline');
    expect(bitwarden.isAsking()).toBeNull();
  });
});
