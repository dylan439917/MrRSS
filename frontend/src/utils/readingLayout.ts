/**
 * Reading layout helpers: line length and estimated reading time.
 */

export type ContentWidth = 'narrow' | 'standard' | 'wide';
export const CONTENT_WIDTHS: readonly ContentWidth[] = ['narrow', 'standard', 'wide'];

// Line length in multiples of the body font size. 40em keeps Latin text near
// 75 characters a line and CJK text near 40 characters.
const MEASURE_EM: Record<ContentWidth, number> = { narrow: 34, standard: 40, wide: 50 };

export function normalizeContentWidth(value: unknown): ContentWidth {
  return CONTENT_WIDTHS.includes(value as ContentWidth) ? (value as ContentWidth) : 'standard';
}

/** Maximum width of the reading column, in pixels, for a body font size. */
export function readingMeasurePx(fontSizePx: number, width: unknown): number {
  const size = Number.isFinite(fontSizePx) && fontSizePx > 0 ? fontSizePx : 16;
  return Math.round(size * MEASURE_EM[normalizeContentWidth(width)]);
}

// Reading speeds for an attentive reader of on-screen text.
const CJK_CHARS_PER_MINUTE = 400;
const WORDS_PER_MINUTE = 230;

const CJK = /[぀-ヿ㐀-䶿一-鿿豈-﫿가-힯]/g;
const WORD = /[\p{L}\p{N}][\p{L}\p{N}'’-]*/gu;

/** Visible text of an HTML fragment, without markup, scripts or styles. */
function textOf(html: string): string {
  return html
    .replace(/<(script|style|pre)\b[\s\S]*?<\/\1>/gi, ' ')
    .replace(/<[^>]+>/g, ' ')
    .replace(/&[a-z#0-9]+;/gi, ' ');
}

/**
 * Estimated minutes to read an HTML article, or 0 when there is too little
 * text to be worth showing. Code blocks are left out: they are skimmed.
 */
export function estimateReadingMinutes(html: string | undefined | null): number {
  if (!html) return 0;
  const text = textOf(html);
  const cjk = text.match(CJK)?.length ?? 0;
  const words = text.replace(CJK, ' ').match(WORD)?.length ?? 0;
  const minutes = cjk / CJK_CHARS_PER_MINUTE + words / WORDS_PER_MINUTE;
  return minutes < 0.5 ? 0 : Math.max(1, Math.round(minutes));
}
