import { describe, expect, it } from 'vitest';
import { CARD_GAP, columnOffsets, columnWindow } from './masonryWindow';

describe('masonry window', () => {
  const offsets = columnOffsets([100, 200, 100, 300, 100]);

  it('places cards with the gap between them', () => {
    expect(offsets).toEqual([0, 116, 332, 448, 764, 880]);
  });

  it('renders every card that overlaps the range, and spacers for the rest', () => {
    // 340..460 touches card 2 (332..432) and card 3 (448..748).
    const window = columnWindow(offsets, 340, 460);
    expect(window).toMatchObject({ start: 2, end: 4 });
    // The rendered column keeps its full height: spacer + gap + cards + gap + spacer.
    const rendered = [100, 300].reduce((sum, h) => sum + h, 0) + CARD_GAP;
    expect(window.before + CARD_GAP + rendered + CARD_GAP + window.after).toBe(
      offsets[5] - CARD_GAP
    );
    expect(window.before).toBe(332 - CARD_GAP);
  });

  it('treats the gap after a card as outside it', () => {
    // Card 0 ends at 100: 101..110 is only the gap, so nothing is shown.
    expect(columnWindow(offsets, 101, 110)).toMatchObject({ start: 1, end: 1 });
    expect(columnWindow(offsets, 50, 110)).toMatchObject({ start: 0, end: 1, before: 0 });
    // 120..130 is inside card 1 only.
    expect(columnWindow(offsets, 120, 130)).toMatchObject({ start: 1, end: 2 });
  });

  it('handles both ends and empty columns', () => {
    expect(columnWindow(offsets, -500, 50)).toMatchObject({ start: 0, end: 1, before: 0 });
    // Card 4 spans 764..864.
    expect(columnWindow(offsets, 800, 5000)).toMatchObject({ start: 4, end: 5, after: 0 });
    expect(columnWindow(offsets, 5000, 6000)).toMatchObject({ start: 5, end: 5, after: 0 });
    expect(columnWindow(columnOffsets([]), 0, 100)).toEqual({
      start: 0,
      end: 0,
      before: 0,
      after: 0,
    });
  });
});
