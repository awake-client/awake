import { CopyPreferences } from './copy-preferences';

describe('CopyPreferences', () => {
  afterEach(() => localStorage.clear());

  it('includes the credentials until told otherwise, and remembers it', () => {
    const preferences = new CopyPreferences();
    expect(preferences.includesCredentials()).toBe(true);

    preferences.setIncludesCredentials(false);
    expect(new CopyPreferences().includesCredentials()).toBe(false);

    preferences.setIncludesCredentials(true);
    expect(new CopyPreferences().includesCredentials()).toBe(true);
  });
});
