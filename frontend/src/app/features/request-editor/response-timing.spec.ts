import { describeResponseTiming } from './response-timing';

describe('describeResponseTiming', () => {
  it('splits the network time and the deserialization', () => {
    expect(
      describeResponseTiming({
        headersMilliseconds: 120,
        downloadMilliseconds: 30,
        deserializationMilliseconds: 4.4,
      }),
    ).toBe('Network: 150 ms (headers 120 ms, body 30 ms)\nAwake deserialization: 4 ms');
  });

  it('shows parts too short to measure', () => {
    expect(
      describeResponseTiming({
        headersMilliseconds: 12,
        downloadMilliseconds: 0,
        deserializationMilliseconds: 0,
      }),
    ).toBe('Network: 12 ms (headers 12 ms, body < 1 ms)\nAwake deserialization: < 1 ms');
  });

  it('leaves out the parts it does not know', () => {
    expect(
      describeResponseTiming({
        headersMilliseconds: 120,
        downloadMilliseconds: null,
        deserializationMilliseconds: null,
      }),
    ).toBe('Network, until headers: 120 ms');
  });
});
