/**
 * Windowing for the masonry gallery: which cards of a column are near the
 * viewport, and how tall the space above and below them is.
 */

/** Vertical gap between cards in a column, in pixels (the grid's gap-4). */
export const CARD_GAP = 16;

/**
 * offsets[i] is where card i starts, measured from the column's top, with
 * the gap after each card included; offsets[n] - CARD_GAP is the column's height.
 */
export function columnOffsets(heights: readonly number[]): number[] {
  const offsets = [0];
  for (const height of heights) offsets.push(offsets[offsets.length - 1] + height + CARD_GAP);
  return offsets;
}

/** First index whose value is greater than `value` (offsets are ascending). */
function upperBound(offsets: readonly number[], value: number, from = 0): number {
  let low = from;
  let high = offsets.length;
  while (low < high) {
    const mid = (low + high) >> 1;
    if (offsets[mid] > value) high = mid;
    else low = mid + 1;
  }
  return low;
}

export interface ColumnWindow {
  start: number;
  end: number;
  /** Height of the spacer before the first rendered card (0: no spacer). */
  before: number;
  /** Height of the spacer after the last rendered card (0: no spacer). */
  after: number;
}

/**
 * The cards of a column that overlap [top, bottom] (column coordinates).
 * The spacers' heights leave room for the flex gap next to them.
 */
export function columnWindow(
  offsets: readonly number[],
  top: number,
  bottom: number
): ColumnWindow {
  const count = offsets.length - 1;
  if (count <= 0) return { start: 0, end: 0, before: 0, after: 0 };
  // A card ends where the next one starts, minus the gap.
  const start = Math.min(count, Math.max(0, upperBound(offsets, top + CARD_GAP) - 1));
  const end = Math.max(start, Math.min(count, upperBound(offsets, bottom, start)));
  return {
    start,
    end,
    before: start > 0 ? offsets[start] - CARD_GAP : 0,
    after: end < count ? offsets[count] - offsets[end] - CARD_GAP : 0,
  };
}
