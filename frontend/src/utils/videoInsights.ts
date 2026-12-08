/**
 * Extension point for video understanding: transcript (subtitle) sources and
 * the honest labelling of what a video summary was made from.
 *
 * MrRSS ships no transcript provider. Without one, any AI summary of a video
 * article is made from the feed's description only, and the UI must say so
 * instead of presenting it as an analysis of the video itself.
 */

export interface TranscriptSegment {
  /** Start and end, in seconds from the beginning of the video. */
  start: number;
  end: number;
  text: string;
}

export interface VideoTranscript {
  /** BCP 47 language tag of the transcript. */
  language: string;
  segments: TranscriptSegment[];
  /** Human-readable origin, e.g. "YouTube captions" or "Local Whisper". */
  source: string;
}

export interface VideoTranscriptProvider {
  /** Stable identifier, used to avoid duplicate registration. */
  id: string;
  /** Whether this provider can fetch a transcript for the given video URL. */
  supports(videoUrl: string): boolean;
  /** Fetches a transcript, or resolves to null when the video has none. */
  fetchTranscript(videoUrl: string, signal?: AbortSignal): Promise<VideoTranscript | null>;
}

const providers: VideoTranscriptProvider[] = [];

/** Registers a transcript provider; a provider with the same id is replaced. */
export function registerTranscriptProvider(provider: VideoTranscriptProvider): () => void {
  const existing = providers.findIndex((p) => p.id === provider.id);
  if (existing >= 0) providers.splice(existing, 1, provider);
  else providers.push(provider);
  return () => {
    const index = providers.indexOf(provider);
    if (index >= 0) providers.splice(index, 1);
  };
}

/** The first registered provider that supports the video, if any. */
export function findTranscriptProvider(videoUrl: string | undefined) {
  if (!videoUrl) return undefined;
  return providers.find((provider) => provider.supports(videoUrl));
}

/**
 * What an AI summary of the article can be based on: the video's transcript
 * when a provider can supply one, otherwise only the feed description. Not a
 * video article: null.
 */
export function videoSummaryBasis(article: {
  video_url?: string;
}): 'transcript' | 'description' | null {
  if (!article.video_url) return null;
  return findTranscriptProvider(article.video_url) ? 'transcript' : 'description';
}
