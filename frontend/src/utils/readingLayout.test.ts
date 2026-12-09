import { describe, expect, it } from 'vitest';
import { estimateReadingMinutes, normalizeContentWidth, readingMeasurePx } from './readingLayout';

describe('readingMeasurePx', () => {
  it('scales the reading column with the font size and width preference', () => {
    expect(readingMeasurePx(16, 'standard')).toBe(640);
    expect(readingMeasurePx(20, 'standard')).toBe(800);
    expect(readingMeasurePx(16, 'narrow')).toBeLessThan(readingMeasurePx(16, 'standard'));
    expect(readingMeasurePx(16, 'wide')).toBeGreaterThan(readingMeasurePx(16, 'standard'));
  });

  it('falls back to standard width and 16px for invalid input', () => {
    expect(normalizeContentWidth('huge')).toBe('standard');
    expect(readingMeasurePx(Number.NaN, undefined)).toBe(640);
  });
});

describe('estimateReadingMinutes', () => {
  const words = (n: number) => Array.from({ length: n }, (_, i) => `word${i}`).join(' ');

  it('returns 0 for empty or very short content', () => {
    expect(estimateReadingMinutes('')).toBe(0);
    expect(estimateReadingMinutes(null)).toBe(0);
    expect(estimateReadingMinutes('<p>Hello world</p>')).toBe(0);
  });

  it('counts words in Latin text and characters in CJK text', () => {
    expect(estimateReadingMinutes(`<p>${words(460)}</p>`)).toBe(2);
    expect(estimateReadingMinutes(`<p>${'阅读'.repeat(600)}</p>`)).toBe(3);
    expect(estimateReadingMinutes(`<p>${'阅'.repeat(400)} ${words(230)}</p>`)).toBe(2);
  });

  it('ignores markup, code, scripts and styles', () => {
    const html =
      `<p class="${'x'.repeat(5000)}">${words(230)}</p>` +
      `<pre>${words(5000)}</pre><script>${words(5000)}</script><style>${words(5000)}</style>`;
    expect(estimateReadingMinutes(html)).toBe(1);
  });
});
