import {
  isFirstLaunch,
  markSetupDone,
  plural,
  repositoryName,
  summarizeImports,
} from './setup-state';

describe('setup state', () => {
  beforeEach(() => localStorage.clear());

  it('is a first launch until a workspace is opened or the setup ran', () => {
    expect(isFirstLaunch(false)).toBe(true);
    expect(isFirstLaunch(true)).toBe(false);

    markSetupDone();
    expect(isFirstLaunch(false)).toBe(false);
  });

  it('names a clone after its repository', () => {
    expect(repositoryName('git@github.com:team/platform-api.git')).toBe('platform-api');
    expect(repositoryName('https://gitlab.com/group/sub/shop/')).toBe('shop');
    expect(repositoryName('https://example.com/repo.git?ref=main')).toBe('repo');
    expect(repositoryName('')).toBe('');
  });

  it('adds up the imports and keeps the failures', () => {
    const summary = summarizeImports([
      {
        label: 'Shop',
        result: { Collections: 1, Requests: 4, Environments: 2, Warnings: ['skipped a socket'] },
      },
      {
        label: 'Billing',
        result: { Collections: 2, Requests: 3, Environments: 0, Warnings: null },
      },
      { label: 'Broken', error: 'no request' },
    ]);

    expect(summary).toEqual({
      collections: 3,
      requests: 7,
      environments: 2,
      warnings: ['Shop: skipped a socket'],
      failures: [{ label: 'Broken', error: 'no request' }],
    });
  });

  it('writes counts with their noun', () => {
    expect(plural(1, 'request')).toBe('1 request');
    expect(plural(0, 'request')).toBe('0 requests');
  });
});
