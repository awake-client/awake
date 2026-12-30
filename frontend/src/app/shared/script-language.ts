import {
  Completion,
  CompletionContext,
  CompletionResult,
  autocompletion,
  closeBrackets,
  closeBracketsKeymap,
  completionKeymap,
} from '@codemirror/autocomplete';
import { javascript, javascriptLanguage } from '@codemirror/lang-javascript';
import { ensureSyntaxTree, syntaxTree } from '@codemirror/language';
import { Diagnostic, linter, lintGutter } from '@codemirror/lint';
import { EditorState, Extension, Prec } from '@codemirror/state';
import { EditorView, hoverTooltip, keymap } from '@codemirror/view';
import type { SyntaxNode, Tree } from '@lezer/common';
import { translate } from '@core/translations';

/** When a script runs, which decides the globals it can use. */
export type ScriptKind = 'pre-request' | 'post-response';

/**
 * One value of the script API. Members are listed for objects whose shape is
 * fixed; open maps such as headers leave them out so any key is accepted.
 */
interface ApiEntry {
  type: 'variable' | 'property' | 'method' | 'namespace';
  /** Type or signature shown next to the name. */
  detail: string;
  documentation: string;
  members?: Record<string, ApiEntry>;
  /** For a method, what a call returns, so a chain can continue after it. */
  returns?: ApiEntry;
}

const LINT_DELAY_MILLISECONDS = 300;
const PARSE_TIMEOUT_MILLISECONDS = 200;
/** Call arguments without nested parentheses, such as ("Production"). */
const CALL_ARGUMENTS = /\((?:[^()'"`]|'[^']*'|"[^"]*")*\)/g;
const IDENTIFIER_CHAIN = /^[A-Za-z_$][\w$]*(?:\(\))?(?:\s*\.\s*[A-Za-z_$][\w$]*(?:\(\))?)*$/;
const CHAIN_BEFORE_CURSOR =
  /(?:[A-Za-z_$][\w$]*(?:\((?:[^()'"`]|'[^']*'|"[^"]*")*\))?\s*\.\s*)*[A-Za-z_$]*$/;
/** The callee whose first argument is a request path. */
const RUN_REQUEST_CALLEE = /^awake\s*\.\s*runRequest$/;
/** What a request path is made of, so the completion replaces all of it. */
const REQUEST_PATH = /^[\w./-]*$/;

const requestEntry = (editable: boolean): ApiEntry => ({
  type: 'variable',
  detail: 'Request',
  documentation: editable
    ? translate('The request about to be sent. Changes to it are applied before sending.')
    : translate('The request that was sent, as a read-only copy.'),
  members: {
    method: {
      type: 'property',
      detail: 'string',
      documentation: translate('HTTP method, such as GET.'),
    },
    url: {
      type: 'property',
      detail: 'string',
      documentation: translate('URL, before variable interpolation.'),
    },
    headers: {
      type: 'property',
      detail: 'Record<string, string>',
      documentation: translate('Enabled headers by name. Delete a key to drop the header.'),
    },
    query: {
      type: 'property',
      detail: 'Record<string, string>',
      documentation: translate('Enabled query parameters by name.'),
    },
    body: { type: 'property', detail: 'string', documentation: translate('Raw body content.') },
  },
});

const responseEntry: ApiEntry = {
  type: 'variable',
  detail: 'Response',
  documentation: translate('The response received. The body holds the first 256 KiB.'),
  members: {
    status: {
      type: 'property',
      detail: 'number',
      documentation: translate('Status code, such as 200.'),
    },
    statusText: {
      type: 'property',
      detail: 'string',
      documentation: translate('Status line, such as "200 OK".'),
    },
    headers: {
      type: 'property',
      detail: 'Record<string, string>',
      documentation: translate(
        'Response headers by canonical name; repeated values are joined with ", ".',
      ),
    },
    body: {
      type: 'property',
      detail: 'string',
      documentation: translate('Body preview, base64 encoded when encoding is "base64".'),
    },
    encoding: { type: 'property', detail: 'string', documentation: '"utf-8" or "base64".' },
    duration: {
      type: 'property',
      detail: 'number',
      documentation: translate('Duration in milliseconds.'),
    },
    cookies: {
      type: 'property',
      detail: 'Record<string, string>',
      documentation: translate(
        'Cookies set by the response, by name, parsed from every Set-Cookie header.',
      ),
    },
    cookieHeader: {
      type: 'property',
      detail: 'string',
      documentation: translate(
        'The cookies set by the response as "name=value; other=value", ready for a Cookie request header.',
      ),
    },
    json: {
      type: 'method',
      detail: '(): any',
      documentation: translate('Parses the body as JSON. Throws when the body is not valid JSON.'),
    },
  },
};

const environmentMembers = (subject: 'selected' | 'named'): Record<string, ApiEntry> => ({
  get: {
    type: 'method',
    detail: '(name: string): string | null',
    documentation:
      subject === 'selected'
        ? translate('Reads a variable of the selected environment.')
        : translate('Reads a variable of this environment.'),
  },
  set: {
    type: 'method',
    detail: '(name: string, value: any): void',
    documentation:
      subject === 'selected'
        ? translate(
            'Saves a variable in the selected environment, in its local overrides, which git ignores. A declared secret is saved in the keychain. Non-string values are stored as JSON.',
          )
        : translate(
            'Saves a variable in this environment, in its local overrides, which git ignores. A declared secret is saved in the keychain. Non-string values are stored as JSON.',
          ),
  },
  unset: {
    type: 'method',
    detail: '(name: string): void',
    documentation:
      subject === 'selected'
        ? translate(
            'Removes a variable from the local overrides of the selected environment, or a secret from the keychain.',
          )
        : translate(
            'Removes a variable from the local overrides of this environment, or a secret from the keychain.',
          ),
  },
});

const namedEnvironmentEntry: ApiEntry = {
  type: 'variable',
  detail: 'NamedEnvironment',
  documentation: translate(
    'An environment opened by name. Its changes are saved but do not affect the running request.',
  ),
  members: {
    name: {
      type: 'property',
      detail: 'string',
      documentation: translate('Display name of the environment, such as "Production".'),
    },
    fileName: {
      type: 'property',
      detail: 'string',
      documentation: translate('File name of the environment, without the .yaml extension.'),
    },
    ...environmentMembers('named'),
  },
};

const logEntry = (documentation: string): ApiEntry => ({
  type: 'method',
  detail: '(...values: any[]): void',
  documentation,
});

const consoleEntry: ApiEntry = {
  type: 'namespace',
  detail: 'Console',
  documentation: translate('Writes to the script logs shown with the response.'),
  members: {
    log: logEntry(translate('Appends a line to the script logs.')),
    info: logEntry(translate('Appends a line to the script logs.')),
    debug: logEntry(translate('Appends a line to the script logs.')),
    warn: logEntry(translate('Appends a line prefixed with "warning:" to the script logs.')),
    error: logEntry(translate('Appends a line prefixed with "error:" to the script logs.')),
  },
};

const awakeEntry = (kind: ScriptKind): ApiEntry => ({
  type: 'namespace',
  detail: 'Awake',
  documentation: translate('Helpers provided by Awake.'),
  members: {
    log: {
      type: 'method',
      detail: '(...values: any[]): void',
      documentation: translate('Appends a line to the script logs shown with the response.'),
    },
    test: {
      type: 'method',
      detail: '(name: string, assertion: boolean | (() => boolean | void)): void',
      documentation: translate(
        'Records an assertion. A function fails when it throws or returns false.',
      ),
    },
    ...(kind === 'pre-request'
      ? {
          runRequest: {
            type: 'method' as const,
            detail: '(path: string, options?: { timeout?: number }): Response',
            documentation: translate(
              'Runs another saved request before this one and returns its response. The path is relative to the workspace, such as collections/auth/login.yaml. The timeout, in milliseconds, bounds that request; the call stays out of the request history.',
            ),
            returns: responseEntry,
          },
        }
      : {}),
    getVariable: {
      type: 'method',
      detail: '(name: string): string | null',
      documentation: translate('Reads a resolved variable.'),
    },
    setVariable: {
      type: 'method',
      detail: '(name: string, value: any): void',
      documentation: translate('Sets a variable for this execution only. Nothing is saved.'),
    },
    environment: {
      type: 'namespace',
      detail: 'Environment',
      documentation: translate(
        'The selected environment. Values set here apply to this request and are saved for the next ones.',
      ),
      members: environmentMembers('selected'),
    },
    collection: {
      type: 'namespace',
      detail: 'Collection',
      documentation: translate(
        'The collection of the request. Values set here are saved in its collection.yaml, shared with the team through git, or in collection.local.yaml when written through .local, which git ignores.',
      ),
      members: {
        setVariable: {
          type: 'method',
          detail: '(name: string, value: any): void',
          documentation: translate(
            'Saves a variable in the collection of the request, committed to git with the collection. The collection must have been saved once in the interface.',
          ),
        },
        unset: {
          type: 'method',
          detail: '(name: string): void',
          documentation: translate('Removes a variable from the collection of the request.'),
        },
        local: {
          type: 'namespace',
          detail: 'LocalCollection',
          documentation: translate(
            'The local overrides of the collection, stored in the git ignored collection.local.yaml and kept on this machine.',
          ),
          members: {
            setVariable: {
              type: 'method',
              detail: '(name: string, value: any): void',
              documentation: translate(
                'Saves a variable in collection.local.yaml, which git ignores so the value stays on this machine. Good for session values such as cookies.',
              ),
            },
            unset: {
              type: 'method',
              detail: '(name: string): void',
              documentation: translate('Removes a variable from collection.local.yaml.'),
            },
          },
        },
      },
    },
    environments: {
      type: 'namespace',
      detail: 'Environments',
      documentation: translate('Any environment visible to this request, opened by name.'),
      members: {
        get: {
          type: 'method',
          detail: '(name: string): NamedEnvironment',
          documentation: translate(
            'Opens an environment by file name or display name, such as "production" or "Production". Throws when no environment matches.',
          ),
          returns: namedEnvironmentEntry,
        },
      },
    },
  },
});

const variablesEntry: ApiEntry = {
  type: 'variable',
  detail: 'Record<string, string>',
  documentation: translate('Every resolved variable by name. Writes apply to this execution only.'),
};

function globalsFor(kind: ScriptKind): Record<string, ApiEntry> {
  const globals: Record<string, ApiEntry> = {
    awake: awakeEntry(kind),
    console: consoleEntry,
    request: requestEntry(kind === 'pre-request'),
    variables: variablesEntry,
  };
  if (kind === 'post-response') {
    globals['response'] = responseEntry;
  }
  return globals;
}

/**
 * JavaScript support for request scripts: highlighting, completions and
 * documentation for the Awake API, and diagnostics for syntax errors and
 * misspelled API members. A pre-request script also completes the request
 * paths given to awake.runRequest, when the workspace has some.
 */
export function scriptLanguage(kind: ScriptKind, requests: readonly string[] = []): Extension {
  const globals = globalsFor(kind);
  return [
    javascript(),
    javascriptLanguage.data.of({ autocomplete: apiCompletions(globals) }),
    ...(kind === 'pre-request' && requests.length > 0
      ? [javascriptLanguage.data.of({ autocomplete: requestCompletions(requests) })]
      : []),
    autocompletion({ activateOnTyping: true }),
    closeBrackets(),
    Prec.high(keymap.of([...closeBracketsKeymap, ...completionKeymap])),
    lintGutter(),
    linter((view) => diagnose(view.state, globals, kind), { delay: LINT_DELAY_MILLISECONDS }),
    hoverTooltip((view, position) => apiTooltip(view, position, globals)),
  ];
}

/** Diagnostics of a script, as the editor reports them. */
export function diagnoseScript(source: string, kind: ScriptKind): Diagnostic[] {
  const state = EditorState.create({ doc: source, extensions: [javascript()] });
  return diagnose(state, globalsFor(kind), kind);
}

// Completions -----------------------------------------------------------------

/**
 * The syntax tree, parsed up to the position. The editor parses for a short
 * time only, so on a busy computer its own tree can stop before the cursor and
 * miss that it is in a string.
 */
function treeUpTo(state: EditorState, position: number): Tree {
  return ensureSyntaxTree(state, position, PARSE_TIMEOUT_MILLISECONDS) ?? syntaxTree(state);
}

function apiCompletions(globals: Record<string, ApiEntry>) {
  return (context: CompletionContext): CompletionResult | null => {
    const node = treeUpTo(context.state, context.pos).resolveInner(context.pos, -1);
    if (['String', 'TemplateString', 'LineComment', 'BlockComment'].includes(node.name)) {
      return null;
    }

    const chain = context.matchBefore(CHAIN_BEFORE_CURSOR);
    if (!chain || (chain.text === '' && !context.explicit)) {
      return null;
    }

    const segments = chainSegments(chain.text.trim() === '' ? '' : chain.text + '_');
    if (!segments) {
      return null;
    }
    const typed = (segments.pop() ?? '').slice(0, -1);
    const members = segments.length === 0 ? globals : resolve(globals, segments)?.members;
    if (!members) {
      return null;
    }

    return {
      from: context.pos - typed.length,
      options: Object.entries(members).map(([name, entry]) => toCompletion(name, entry)),
      validFor: /^[\w$]*$/,
    };
  };
}

function toCompletion(name: string, entry: ApiEntry): Completion {
  return {
    label: name,
    type: entry.type === 'namespace' ? 'namespace' : entry.type,
    detail: entry.detail,
    info: entry.documentation,
    boost: 1,
  };
}

/** Completes the first argument of awake.runRequest with a request path. */
function requestCompletions(requests: readonly string[]) {
  return (context: CompletionContext): CompletionResult | null => {
    const from = runRequestPathStart(context.state, context.pos);
    if (from === null || !REQUEST_PATH.test(context.state.sliceDoc(from, context.pos))) {
      return null;
    }
    return {
      from,
      options: requests.map((request) => ({ label: request, type: 'text', detail: 'Request' })),
      validFor: REQUEST_PATH,
    };
  };
}

/**
 * Where the path string starts, when the cursor sits in the first argument of
 * awake.runRequest. Null anywhere else, including its other arguments.
 */
function runRequestPathStart(state: EditorState, position: number): number | null {
  const node = treeUpTo(state, position).resolveInner(position, -1);
  if (node.name !== 'String' && node.name !== 'TemplateString') {
    return null;
  }
  const argumentsList = node.parent;
  const call = argumentsList?.parent;
  if (!argumentsList || argumentsList.name !== 'ArgList' || call?.name !== 'CallExpression') {
    return null;
  }
  const callee = call.firstChild;
  if (
    !callee ||
    callee.name !== 'MemberExpression' ||
    !RUN_REQUEST_CALLEE.test(state.sliceDoc(callee.from, callee.to))
  ) {
    return null;
  }
  // The path is the first argument; a timeout object follows it.
  let argument = argumentsList.firstChild;
  while (argument && argument.name === '(') {
    argument = argument.nextSibling;
  }
  if (argument?.from !== node.from) {
    return null;
  }
  const start = node.from + 1;
  return position >= start ? start : null;
}

/**
 * Splits a member chain such as awake.environments.get("x").set into its
 * segments, calls ending in "()". Returns null for anything more complex.
 */
function chainSegments(text: string): string[] | null {
  if (text === '') {
    return [''];
  }
  const simplified = text.replace(CALL_ARGUMENTS, '()');
  if (!IDENTIFIER_CHAIN.test(simplified)) {
    return null;
  }
  return simplified.split('.').map((segment) => segment.trim());
}

function resolve(globals: Record<string, ApiEntry>, path: string[]): ApiEntry | undefined {
  let members: Record<string, ApiEntry> | undefined = globals;
  let entry: ApiEntry | undefined;
  for (const segment of path) {
    const called = segment.endsWith('()');
    const name = called ? segment.slice(0, -2) : segment;
    entry = members && Object.hasOwn(members, name) ? members[name] : undefined;
    if (entry && called) {
      entry = entry.returns;
    }
    if (!entry) {
      return undefined;
    }
    members = entry.members;
  }
  return entry;
}

// Diagnostics -----------------------------------------------------------------

function diagnose(
  state: EditorState,
  globals: Record<string, ApiEntry>,
  kind: ScriptKind,
): Diagnostic[] {
  const tree = ensureSyntaxTree(state, state.doc.length, PARSE_TIMEOUT_MILLISECONDS);
  if (!tree) {
    return [];
  }

  const diagnostics: Diagnostic[] = [];
  const declared = declaredNames(state, tree.topNode);

  tree.iterate({
    enter: (reference) => {
      if (reference.type.isError) {
        diagnostics.push(syntaxError(state, reference.from, reference.to));
        return false;
      }
      if (reference.name === 'VariableName' && kind === 'pre-request') {
        const name = state.sliceDoc(reference.from, reference.to);
        if (name === 'response' && !declared.has(name)) {
          diagnostics.push({
            from: reference.from,
            to: reference.to,
            severity: 'error',
            message: translate('response is only available in the post-response script.'),
          });
        }
      }
      if (reference.name === 'MemberExpression') {
        const diagnostic = unknownMember(state, reference.node, globals, declared);
        if (diagnostic) {
          diagnostics.push(diagnostic);
        }
      }
      return undefined;
    },
  });

  return diagnostics;
}

function syntaxError(state: EditorState, from: number, to: number): Diagnostic {
  // An error node may be empty, at the end of the document for example; the
  // range still needs a character to underline.
  const start = Math.min(from, Math.max(0, state.doc.length - 1));
  const end = Math.max(to, Math.min(start + 1, state.doc.length));
  const line = state.doc.lineAt(start);
  return {
    from: start,
    to: end,
    severity: 'error',
    message: translate('Syntax error on line {number}.', { number: line.number }),
  };
}

function unknownMember(
  state: EditorState,
  node: SyntaxNode,
  globals: Record<string, ApiEntry>,
  declared: Set<string>,
): Diagnostic | null {
  const property = node.lastChild;
  if (!property || property.name !== 'PropertyName') {
    return null;
  }
  const segments = chainSegments(state.sliceDoc(node.from, node.to));
  if (!segments || declared.has(segments[0].replace('()', ''))) {
    return null;
  }
  const name = segments.pop() ?? '';
  const owner = resolve(globals, segments);
  if (!owner?.members || Object.hasOwn(owner.members, name)) {
    return null;
  }

  const suggestion = closestName(name, Object.keys(owner.members));
  return {
    from: property.from,
    to: property.to,
    severity: 'warning',
    message:
      translate('{owner} has no member "{name}".', { owner: segments.join('.'), name }) +
      (suggestion ? ' ' + translate('Did you mean "{name}"?', { name: suggestion }) : ''),
  };
}

/** Names the script declares itself, which shadow the Awake globals. */
function declaredNames(state: EditorState, top: SyntaxNode): Set<string> {
  const names = new Set<string>();
  const cursor = top.cursor();
  do {
    if (cursor.name === 'VariableDefinition') {
      names.add(state.sliceDoc(cursor.from, cursor.to));
    }
  } while (cursor.next());
  return names;
}

function closestName(name: string, candidates: string[]): string | null {
  const maximumDistance = Math.max(1, Math.floor(name.length / 3));
  let best: string | null = null;
  let bestDistance = Number.POSITIVE_INFINITY;
  for (const candidate of candidates) {
    const distance = editDistance(name.toLowerCase(), candidate.toLowerCase());
    if (distance < bestDistance) {
      best = candidate;
      bestDistance = distance;
    }
  }
  return bestDistance <= maximumDistance ? best : null;
}

function editDistance(first: string, second: string): number {
  let previous = Array.from({ length: second.length + 1 }, (_, position) => position);
  for (let row = 1; row <= first.length; row++) {
    const current = [row];
    for (let column = 1; column <= second.length; column++) {
      const substitution = first[row - 1] === second[column - 1] ? 0 : 1;
      current[column] = Math.min(
        previous[column] + 1,
        current[column - 1] + 1,
        previous[column - 1] + substitution,
      );
    }
    previous = current;
  }
  return previous[second.length];
}

// Documentation on hover ------------------------------------------------------

function apiTooltip(view: EditorView, position: number, globals: Record<string, ApiEntry>) {
  const node = treeUpTo(view.state, position).resolveInner(position, 1);
  if (node.name !== 'VariableName' && node.name !== 'PropertyName') {
    return null;
  }

  const expression = node.name === 'PropertyName' && node.parent ? node.parent : node;
  const path = chainSegments(view.state.sliceDoc(expression.from, expression.to));
  const entry = path ? resolve(globals, path) : undefined;
  if (!path || !entry) {
    return null;
  }
  if (!entry) {
    return null;
  }

  return {
    pos: node.from,
    end: node.to,
    above: true,
    create: () => {
      const dom = document.createElement('div');
      dom.className = 'cm-script-documentation';
      const signature = document.createElement('code');
      signature.textContent = `${path.join('.')}${entry.type === 'method' ? '' : ': '}${entry.detail}`;
      const documentation = document.createElement('p');
      documentation.textContent = entry.documentation;
      dom.append(signature, documentation);
      return { dom };
    },
  };
}
