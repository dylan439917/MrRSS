import { describe, expect, it } from 'vitest';
import { formatMediaDuration } from './mediaDuration';

describe('formatMediaDuration', () => {
  it.each([
    [undefined, ''],
    [0, ''],
    [-3, ''],
    [Number.NaN, ''],
    [5, '0:05'],
    [245, '4:05'],
    [3600, '1:00:00'],
    [3723.9, '1:02:03'],
  ])('%s → %s', (input, expected) => {
    expect(formatMediaDuration(input as number)).toBe(expected);
  });
});
