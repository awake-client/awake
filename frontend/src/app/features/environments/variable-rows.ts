import { reservedVariable } from '@shared/environment-authentication';
import { isSecretReference } from '@shared/secret-reference';
import { translate } from '@core/translations';

/** A variable of the editor, plain or secret. */
export interface VariableRow {
  name: string;
  /** For a secret, a value typed here and not stored yet: a stored one is never read back. */
  value: string;
  isSecret: boolean;
  /** Where a password manager keeps the secret; empty for the keychain. */
  reference: string;
  /** Whether the saved file already declares the secret, which fixes its name. */
  isDeclared: boolean;
  /** What the lock replaced since the last save, to undo it. */
  replaced?: ReplacedRow;
}

interface ReplacedRow {
  /** The row before, or null when the lock of a local override added it. */
  row: VariableRow | null;
  /** The local override whose value moved into the secret. */
  local: VariableRow | null;
}

/** The variables shared with the team, and the local ones that override them. */
export interface VariableLists {
  variables: VariableRow[];
  localVariables: VariableRow[];
}

export interface CollectedVariables {
  variables: Record<string, string>;
  secretNames: string[];
  secretReferences: Record<string, string>;
  /** Values typed for secrets of the keychain, to store. */
  secretValues: Record<string, string>;
}

const SECRET_NAME = /token|secret|passw(or)?d|api[-_]?key|private[-_]?key|credential/i;
const ADDRESS_NAME = /(ur[il]|endpoint|expiry|type)$/i;

export function plainRow(name = '', value = ''): VariableRow {
  return { name, value, isSecret: false, reference: '', isDeclared: false };
}

/** Lists the variables and secrets of a saved environment together, by name. */
export function savedRows(
  variables: Record<string, string | undefined> | null | undefined,
  secretNames: readonly string[] = [],
  references: Record<string, string> = {},
): VariableRow[] {
  return [
    ...Object.entries(variables ?? {}).map(([name, value]) => plainRow(name, value ?? '')),
    ...secretNames.map((name) => ({
      name,
      value: '',
      isSecret: true,
      reference: references[name] ?? '',
      isDeclared: true,
    })),
  ].sort((first, second) => first.name.localeCompare(second.name));
}

/**
 * Makes a variable secret. The value of its local override moves along, since
 * it is the one in use. Until the environment is saved, unlockRow undoes it.
 */
export function lockRow(lists: VariableLists, index: number): VariableLists {
  const row = lists.variables[index];
  const name = row.name.trim();
  const before = row.replaced?.row;
  if (before?.isSecret && before.name === name) {
    return {
      ...lists,
      variables: replaceAt(lists.variables, index, { ...before, value: row.value }),
    };
  }

  const local =
    name === '' ? undefined : lists.localVariables.find((entry) => entry.name.trim() === name);
  const secret: VariableRow = {
    ...plainRow(name, local?.value || row.value),
    isSecret: true,
    replaced: { row: plainRow(row.name, row.value), local: local ?? null },
  };
  return {
    variables: replaceAt(lists.variables, index, secret),
    localVariables: lists.localVariables.filter((entry) => entry !== local),
  };
}

/** Moves a local override into a secret, declared with the variables. */
export function lockLocalRow(lists: VariableLists, localIndex: number): VariableLists {
  const local = lists.localVariables[localIndex];
  const name = local.name.trim();
  const index = lists.variables.findIndex((row) => name !== '' && row.name.trim() === name);
  const shared = lists.variables[index];
  if (shared && !shared.isSecret) {
    return lockRow(lists, index);
  }

  const localVariables = lists.localVariables.filter((entry) => entry !== local);
  if (shared) {
    return {
      variables: replaceAt(lists.variables, index, { ...shared, value: local.value }),
      localVariables,
    };
  }
  const secret: VariableRow = {
    ...plainRow(name, local.value),
    isSecret: true,
    replaced: { row: null, local },
  };
  return { variables: [...lists.variables, secret], localVariables };
}

/**
 * Makes a secret a plain variable again. A lock that is not saved yet is
 * undone. Otherwise the value starts empty, so that a secret is never written
 * in a file by mistake.
 */
export function unlockRow(lists: VariableLists, index: number): VariableLists {
  const row = lists.variables[index];
  const replaced = row.replaced;
  if (replaced) {
    return {
      variables: replaced.row
        ? replaceAt(lists.variables, index, replaced.row)
        : lists.variables.filter((_row, position) => position !== index),
      localVariables: replaced.local
        ? [...lists.localVariables, replaced.local]
        : lists.localVariables,
    };
  }
  const plain: VariableRow = { ...plainRow(row.name), replaced: { row, local: null } };
  return { ...lists, variables: replaceAt(lists.variables, index, plain) };
}

/** True for a plain value whose name suggests it should be a secret. */
export function looksLikeSecret(row: VariableRow): boolean {
  const name = row.name.trim();
  return (
    !row.isSecret &&
    row.value.trim() !== '' &&
    !row.value.includes('{{') &&
    SECRET_NAME.test(name) &&
    !ADDRESS_NAME.test(name) &&
    !reservedVariable(name)
  );
}

/**
 * Reads the rows into what the environment file and the keychain hold. Rows
 * left entirely empty are skipped.
 *
 * @throws Error when a name is missing or used twice, or a reference is wrong.
 */
export function collectVariables(
  rows: VariableRow[],
  kind: 'variable' | 'local override' = 'variable',
): CollectedVariables {
  const collected: CollectedVariables = {
    variables: {},
    secretNames: [],
    secretReferences: {},
    secretValues: {},
  };
  const names = new Set<string>();
  for (const row of rows) {
    const name = row.name.trim();
    if (name === '') {
      if (row.isSecret && (row.value !== '' || row.reference !== '')) {
        throw new Error(translate('A secret needs a name.'));
      }
      continue;
    }
    if (names.has(name)) {
      throw new Error(
        kind === 'variable'
          ? translate('The variable {name} is declared twice.', { name })
          : translate('The local override {name} is declared twice.', { name }),
      );
    }
    names.add(name);

    if (!row.isSecret) {
      collected.variables[name] = row.value;
      continue;
    }
    collected.secretNames.push(name);
    const reference = row.reference.trim();
    if (reference !== '') {
      if (!isSecretReference(reference)) {
        throw new Error(
          translate('The reference of {name} must look like bitwarden://<item id>/password.', {
            name,
          }),
        );
      }
      collected.secretReferences[name] = reference;
    } else if (row.value !== '') {
      collected.secretValues[name] = row.value;
    }
  }
  return collected;
}

/** Keeps the order of the saved file, so that it only changes where needed. */
export function inSavedOrder(names: string[], saved: readonly string[]): string[] {
  return [
    ...saved.filter((name) => names.includes(name)),
    ...names.filter((name) => !saved.includes(name)),
  ];
}

function replaceAt(rows: VariableRow[], index: number, row: VariableRow): VariableRow[] {
  return rows.map((current, position) => (position === index ? row : current));
}
