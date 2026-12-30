/**
 * A reference tells where a password manager keeps the value of a secret, such
 * as `bitwarden://<item>/password`. It has the form Awake accepts on disk.
 */
const REFERENCE_PATTERN = /^[a-z][a-z0-9-]*:\/\/[^\s,]+$/;

export function isSecretReference(text: string): boolean {
  return REFERENCE_PATTERN.test(text);
}

export interface UnapprovedReference {
  name: string;
  reference: string;
}

const UNAPPROVED_PATTERN = /secrets: reference not approved: (.+)$/;

/**
 * Reads, from the error of a request, the references the user has to approve
 * before the workspace can use them. Empty for any other error.
 */
export function unapprovedReferences(message: string): UnapprovedReference[] {
  const list = message.match(UNAPPROVED_PATTERN)?.[1];
  if (!list) {
    return [];
  }
  return list.split(', ').flatMap((entry) => {
    const [name, reference] = entry.split(' from ');
    return name && reference && isSecretReference(reference) ? [{ name, reference }] : [];
  });
}
