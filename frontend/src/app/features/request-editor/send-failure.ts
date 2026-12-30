import { translate } from '@core/translations';
import { backendSentence } from '@core/backend-texts';

/** A friendly explanation of why a request could not be sent. */
export interface SendFailure {
  title: string;
  hint: string;
  /** The raw error, kept for the details disclosure. */
  details: string;
}

interface Rule {
  matches: RegExp;
  describe: (match: RegExpMatchArray) => Omit<SendFailure, 'details'>;
}

const RULES: Rule[] = [
  {
    matches: /bitwarden: (.+)$/,
    describe: ([, reason]) => ({
      title: translate('Bitwarden secret not read'),
      hint: backendSentence(reason),
    }),
  },
  {
    matches: /secrets: reference not approved/,
    describe: () => ({
      title: translate('Secret waiting for your approval'),
      hint: translate(
        'This request uses a secret from your password manager. Awake asks before a workspace reads one for the first time.',
      ),
    }),
  },
  {
    matches: /secrets: no password manager can read this reference: (\S+) from (\S+)/,
    describe: ([, name, reference]) => ({
      title: translate('Password manager not supported'),
      hint: translate('Awake cannot read {name} from {reference}.', { name, reference }),
    }),
  },
  {
    matches: /lookup ([^\s:]+).*no such host/i,
    describe: ([, host]) => ({
      title: translate('Host not found'),
      hint: translate(
        'Could not resolve {host}. Check the URL, your internet connection or your VPN.',
        { host },
      ),
    }),
  },
  {
    matches: /network is unreachable|no route to host/i,
    describe: () => ({
      title: translate('Network unreachable'),
      hint: translate('You seem to be offline. Check your internet connection.'),
    }),
  },
  {
    matches: /connection refused/i,
    describe: () => ({
      title: translate('Connection refused'),
      hint: translate(
        'The server is not accepting connections. Is it running, and is the port right?',
      ),
    }),
  },
  {
    matches: /deadline exceeded|Client\.Timeout|i\/o timeout|timed out/i,
    describe: () => ({
      title: translate('Request timed out'),
      hint: translate('The server took too long to respond.'),
    }),
  },
  {
    matches: /x509|certificate|tls:/i,
    describe: () => ({
      title: translate('Secure connection failed'),
      hint: translate('The server certificate could not be verified.'),
    }),
  },
  {
    matches: /connection reset|EOF/,
    describe: () => ({
      title: translate('Connection closed'),
      hint: translate('The server closed the connection before responding.'),
    }),
  },
  {
    matches:
      /unsupported protocol scheme|missing protocol scheme|invalid URL|no Host in request URL/i,
    describe: () => ({
      title: translate('Invalid URL'),
      hint: translate('Check that the URL starts with http:// or https:// and has a host.'),
    }),
  },
  {
    matches: /context canceled/i,
    describe: () => ({
      title: translate('Request cancelled'),
      hint: translate('The request was stopped before it completed.'),
    }),
  },
];

export function describeSendFailure(message: string): SendFailure {
  for (const rule of RULES) {
    const match = message.match(rule.matches);
    if (match) {
      return { ...rule.describe(match), details: message };
    }
  }
  return {
    title: translate('The request could not be sent'),
    hint: message,
    details: '',
  };
}
