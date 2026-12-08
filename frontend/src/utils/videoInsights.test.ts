import { afterEach, describe, expect, it } from 'vitest';
import {
  findTranscriptProvider,
  registerTranscriptProvider,
  videoSummaryBasis,
  type VideoTranscriptProvider,
} from './videoInsights';

const cleanups: Array<() => void> = [];
afterEach(() => cleanups.splice(0).forEach((cleanup) => cleanup()));

function provider(id: string, host: string): VideoTranscriptProvider {
  return {
    id,
    supports: (url) => new URL(url).hostname.endsWith(host),
    fetchTranscript: async () => ({ language: 'en', segments: [], source: id }),
  };
}

describe('videoSummaryBasis', () => {
  it('is null for articles without a video', () => {
    expect(videoSummaryBasis({})).toBeNull();
  });

  it('falls back to the description when no provider supports the video', () => {
    expect(videoSummaryBasis({ video_url: 'https://www.youtube.com/watch?v=x' })).toBe(
      'description'
    );
  });

  it('uses the transcript once a provider supports the video', () => {
    cleanups.push(registerTranscriptProvider(provider('yt', 'youtube.com')));
    expect(videoSummaryBasis({ video_url: 'https://www.youtube.com/watch?v=x' })).toBe(
      'transcript'
    );
    expect(videoSummaryBasis({ video_url: 'https://vimeo.com/1' })).toBe('description');
  });
});

describe('registerTranscriptProvider', () => {
  it('replaces a provider with the same id and can be undone', () => {
    const first = provider('p', 'a.example');
    const second = provider('p', 'b.example');
    cleanups.push(registerTranscriptProvider(first));
    const undo = registerTranscriptProvider(second);
    expect(findTranscriptProvider('https://a.example/v')).toBeUndefined();
    expect(findTranscriptProvider('https://b.example/v')).toBe(second);
    undo();
    expect(findTranscriptProvider('https://b.example/v')).toBeUndefined();
  });
});
