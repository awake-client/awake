import { isSecretReference, unapprovedReferences } from './secret-reference';

describe('isSecretReference', () => {
  it('accepts a scheme and a path without spaces', () => {
    expect(isSecretReference('bitwarden://item/password')).toBe(true);
    for (const text of [
      '',
      'item/password',
      'bitwarden://',
      'bitwarden://a b',
      'bitwarden://a,b',
    ]) {
      expect(isSecretReference(text)).toBe(false);
    }
  });
});

describe('unapprovedReferences', () => {
  it('lists the references an error names', () => {
    expect(
      unapprovedReferences(
        'secrets: reference not approved: token from bitwarden://a/password, key from bitwarden://b/key',
      ),
    ).toEqual([
      { name: 'token', reference: 'bitwarden://a/password' },
      { name: 'key', reference: 'bitwarden://b/key' },
    ]);
  });

  it('ignores other errors', () => {
    expect(unapprovedReferences('connection refused')).toEqual([]);
  });
});
