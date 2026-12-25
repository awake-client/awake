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
    lines.push(`Network, until headers: ${headers}`);
  } else {
    const network = formatMilliseconds(headersMilliseconds + downloadMilliseconds);
    const download = formatMilliseconds(downloadMilliseconds);
    lines.push(`Network: ${network} (headers ${headers}, body ${download})`);
  }
  if (deserializationMilliseconds !== null) {
    lines.push(`Awake deserialization: ${formatMilliseconds(deserializationMilliseconds)}`);
  }

  return lines.join('\n');
}

function formatMilliseconds(milliseconds: number): string {
  return milliseconds < 1 ? '< 1 ms' : `${Math.round(milliseconds)} ms`;
}
