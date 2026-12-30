import {
  VariableRow,
  collectVariables,
  inSavedOrder,
  lockLocalRow,
  lockRow,
  looksLikeSecret,
  plainRow,
  savedRows,
  unlockRow,
} from './variable-rows';

const secretRow = (name: string, value = '', reference = ''): VariableRow => ({
  ...plainRow(name, value),
  isSecret: true,
  reference,
});

describe('lockRow', () => {
  it('moves the value in use, the local one, and can be undone', () => {
    const lists = {
      variables: [plainRow('token', 'shared')],
      localVariables: [plainRow('prm', '1'), plainRow('token', 'mine')],
    };
    const locked = lockRow(lists, 0);
    expect(locked.variables[0]).toMatchObject({ name: 'token', value: 'mine', isSecret: true });
    expect(locked.localVariables).toEqual([plainRow('prm', '1')]);
    expect(unlockRow(locked, 0)).toEqual(lists);
  });

  it('restores a saved secret unlocked by mistake', () => {
    const [saved] = savedRows({}, ['token'], { token: 'bitwarden://1/password' });
    const unlocked = unlockRow({ variables: [saved], localVariables: [] }, 0);
    expect(unlocked.variables[0]).toMatchObject({ value: '', isSecret: false, reference: '' });
    expect(lockRow(unlocked, 0).variables).toEqual([saved]);
  });
});

describe('lockLocalRow', () => {
  it('declares a secret for an override without a shared variable', () => {
    const lists = { variables: [], localVariables: [plainRow('token', 'mine')] };
    const locked = lockLocalRow(lists, 0);
    expect(locked.variables[0]).toMatchObject({ name: 'token', value: 'mine', isSecret: true });
    expect(locked.localVariables).toEqual([]);
    expect(unlockRow(locked, 0)).toEqual(lists);
  });

  it('locks the shared variable of the same name', () => {
    const locked = lockLocalRow(
      { variables: [plainRow('token')], localVariables: [plainRow('token', 'mine')] },
      0,
    );
    expect(locked.variables.length).toBe(1);
    expect(locked.variables[0]).toMatchObject({ value: 'mine', isSecret: true });
  });
});

describe('looksLikeSecret', () => {
  it('tells by the name, for a value written in clear', () => {
    expect(looksLikeSecret(plainRow('accessToken', 'abc'))).toBe(true);
    expect(looksLikeSecret(plainRow('api_key', 'abc'))).toBe(true);
    expect(looksLikeSecret(plainRow('accessToken'))).toBe(false);
    expect(looksLikeSecret(plainRow('accessToken', '{{other}}'))).toBe(false);
    expect(looksLikeSecret(plainRow('tokenUrl', 'https://example.com'))).toBe(false);
    expect(looksLikeSecret(plainRow('baseUrl', 'https://example.com'))).toBe(false);
    expect(looksLikeSecret(secretRow('token', 'abc'))).toBe(false);
  });
});

describe('collectVariables', () => {
  it('never puts the value of a secret among the variables', () => {
    expect(
      collectVariables([
        plainRow('baseUrl', 'https://example.com'),
        plainRow(),
        secretRow('token', 'abc'),
        secretRow('password'),
        secretRow('clientSecret', 'ignored', 'bitwarden://1/password'),
      ]),
    ).toEqual({
      variables: { baseUrl: 'https://example.com' },
      secretNames: ['token', 'password', 'clientSecret'],
      secretReferences: { clientSecret: 'bitwarden://1/password' },
      secretValues: { token: 'abc' },
    });
  });

  it('refuses a name used twice, a secret without a name and a wrong reference', () => {
    expect(() => collectVariables([plainRow('token'), secretRow('token')])).toThrow('twice');
    expect(() => collectVariables([secretRow(' ', 'abc')])).toThrow('needs a name');
    expect(() => collectVariables([secretRow('token', '', 'nope')])).toThrow('reference');
  });
});

describe('inSavedOrder', () => {
  it('keeps the saved names first, in their order', () => {
    expect(inSavedOrder(['a', 'b', 'c'], ['c', 'gone', 'a'])).toEqual(['c', 'a', 'b']);
  });
});
