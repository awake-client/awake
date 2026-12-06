import { isViewPage, parseViewMessage, resolvedTheme } from './plugin-frame-protocol';

describe('parseViewMessage', () => {
  it('reads ready and invoke messages', () => {
    expect(parseViewMessage({ type: 'awake:ready' })).toEqual({ type: 'awake:ready' });
    expect(
      parseViewMessage({ type: 'awake:invoke', id: 3, handler: 'decode', payload: { a: 1 } }),
    ).toEqual({
      type: 'awake:invoke',
      id: 3,
      handler: 'decode',
      payload: { a: 1 },
    });
  });

  it('defaults a missing payload to null', () => {
    expect(parseViewMessage({ type: 'awake:invoke', id: 1, handler: 'run' })).toEqual({
      type: 'awake:invoke',
      id: 1,
      handler: 'run',
      payload: null,
    });
  });

  it('rejects anything else', () => {
    const rejected: unknown[] = [
      null,
      'awake:ready',
      { type: 'awake:navigate', url: 'https://example.com' },
      { type: 'awake:invoke', id: '1', handler: 'run' },
      { type: 'awake:invoke', id: 1.5, handler: 'run' },
      { type: 'awake:invoke', id: 1, handler: '../escape' },
      { type: 'awake:invoke', id: 1, handler: 'a'.repeat(65) },
      { type: 'awake:invoke', id: 1 },
    ];
    for (const message of rejected) {
      expect(parseViewMessage(message)).toBeNull();
    }
  });
});

describe('resolvedTheme', () => {
  it('follows the system only when asked to', () => {
    expect(resolvedTheme('system', true)).toBe('dark');
    expect(resolvedTheme('system', false)).toBe('light');
    expect(resolvedTheme('light', true)).toBe('light');
  });

  it('uses the scheme of the chosen theme', () => {
    expect(resolvedTheme('midnight', false)).toBe('dark');
    expect(resolvedTheme('paper', true)).toBe('light');
  });
});

describe('isViewPage', () => {
  it('accepts the first document of a sandboxed frame', () => {
    expect(isViewPage('null', 1)).toBe(true);
    expect(isViewPage(null, 1)).toBe(true);
  });

  it('refuses a page the frame navigated to, or another origin', () => {
    expect(isViewPage('null', 2)).toBe(false);
    expect(isViewPage('null', 0)).toBe(false);
    expect(isViewPage('https://evil.example', 1)).toBe(false);
  });
});
