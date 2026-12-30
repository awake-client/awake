import { translate } from '@core/translations';

/** Measured parts of a response time; null when a part is unknown. */
export interface ResponseTiming {
  headersMilliseconds: number;
  downloadMilliseconds: number | null;
  deserializationMilliseconds: number | null;
}

/** Describes where the time of a response went, one part per line. */
export function describeResponseTiming(timing: ResponseTiming): string {
  const { headersMilliseconds, downloadMilliseconds, deserializationMilliseconds } = timing;
  const headers = formatMilliseconds(headersMilliseconds);
  const lines: string[] = [];

  if (downloadMilliseconds === null) {
    lines.push(translate('Network, until headers: {headers}', { headers }));
  } else {
    const network = formatMilliseconds(headersMilliseconds + downloadMilliseconds);
    const download = formatMilliseconds(downloadMilliseconds);
    lines.push(
      translate('Network: {network} (headers {headers}, body {download})', {
        network,
        headers,
        download,
      }),
    );
  }
  if (deserializationMilliseconds !== null) {
    lines.push(
      translate('Awake deserialization: {format}', {
        format: formatMilliseconds(deserializationMilliseconds),
      }),
    );
  }

  return lines.join('\n');
}

function formatMilliseconds(milliseconds: number): string {
  return milliseconds < 1 ? '< 1 ms' : `${Math.round(milliseconds)} ms`;
}
