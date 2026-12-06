import { THEMES, ThemePreference } from '@core/theme-store';

/**
 * Messages a plugin view, running in a sandboxed frame, exchanges with the
 * interface. The frame has no access to the application: it can only ask the
 * host page for its context and call the handlers its plugin registered.
 */

/** Largest handler name a view may send. */
const MAXIMUM_HANDLER_LENGTH = 64;

const HANDLER_PATTERN = /^[A-Za-z][A-Za-z0-9_]*$/;

/** The view is ready and waits for its context. */
export interface ReadyMessage {
  type: 'awake:ready';
}

/** The view calls a handler of its plugin; the host answers with the same id. */
export interface InvokeMessage {
  type: 'awake:invoke';
  id: number;
  handler: string;
  payload: unknown;
}

export type ViewMessage = ReadyMessage | InvokeMessage;

/** What the host sends a view: its context, then the answers to its calls. */
export type HostMessage =
  | { type: 'awake:context'; theme: 'light' | 'dark'; kind: 'response' | 'request'; data: unknown }
  | { type: 'awake:result'; id: number; result: unknown }
  | { type: 'awake:error'; id: number; message: string };

/**
 * Reads a message from a view, or returns null for anything else: a view is
 * untrusted, so every field is checked.
 */
export function parseViewMessage(data: unknown): ViewMessage | null {
  if (typeof data !== 'object' || data === null) {
    return null;
  }
  const message = data as Record<string, unknown>;
  switch (message['type']) {
    case 'awake:ready':
      return { type: 'awake:ready' };
    case 'awake:invoke': {
      const id = message['id'];
      const handler = message['handler'];
      if (
        typeof id !== 'number' ||
        !Number.isSafeInteger(id) ||
        typeof handler !== 'string' ||
        handler.length > MAXIMUM_HANDLER_LENGTH ||
        !HANDLER_PATTERN.test(handler)
      ) {
        return null;
      }
      return { type: 'awake:invoke', id, handler, payload: message['payload'] ?? null };
    }
    default:
      return null;
  }
}

/** Origin of every page in a frame sandboxed without same-origin access. */
const OPAQUE_ORIGIN = 'null';

/**
 * Whether the frame may talk with the interface: it shows the view page it was
 * given, its first document, from a sandboxed origin. A later document means
 * the page navigated the frame, maybe to a website, which keeps the same
 * window object, so it gets no data and calls no handler.
 */
export function isViewPage(origin: string | null, loads: number): boolean {
  return loads === 1 && (origin === null || origin === OPAQUE_ORIGIN);
}

/**
 * Whether a view should draw light or dark: the scheme of the chosen theme,
 * or the system one, read from the media query, for `system`.
 */
export function resolvedTheme(preference: ThemePreference, prefersDark: boolean): 'light' | 'dark' {
  const theme = THEMES.find((candidate) => candidate.id === preference);
  if (theme) {
    return theme.scheme;
  }
  return prefersDark ? 'dark' : 'light';
}
