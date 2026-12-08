import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createPinia, setActivePinia } from 'pinia';
import { usePlayerStore, type PlayerEpisode } from './player';

/** Minimal stand-in for HTMLAudioElement: jsdom does not play media. */
class FakeAudio extends EventTarget {
  static instances: FakeAudio[] = [];
  private source = '';
  // Like a browser, loading a new source resets the position and metadata.
  get src() {
    return this.source;
  }
  set src(value: string) {
    this.source = value;
    this.currentTime = 0;
    this.duration = NaN;
    this.readyState = 0;
  }
  preload = '';
  currentTime = 0;
  duration = NaN;
  readyState = 0;
  playbackRate = 1;
  volume = 1;
  buffered = { length: 0, end: () => 0 };
  failNextPlay = false;
  constructor() {
    super();
    FakeAudio.instances.push(this);
  }
  async play() {
    if (this.failNextPlay) {
      this.failNextPlay = false;
      throw new Error('NotAllowedError');
    }
    this.dispatchEvent(new Event('play'));
    this.dispatchEvent(new Event('playing'));
  }
  pause() {
    this.dispatchEvent(new Event('pause'));
  }
  removeAttribute(name: string) {
    if (name === 'src') this.source = '';
  }
  /** Simulates the browser reading the file's metadata. */
  loadMetadata(duration: number) {
    this.duration = duration;
    this.readyState = 1;
    this.dispatchEvent(new Event('loadedmetadata'));
  }
  tick(time: number) {
    this.currentTime = time;
    this.dispatchEvent(new Event('timeupdate'));
  }
}

const episode = (id: number, extra: Partial<PlayerEpisode> = {}): PlayerEpisode => ({
  articleId: id,
  audioUrl: `https://example.org/${id}.mp3`,
  title: `Episode ${id}`,
  showTitle: 'Show',
  ...extra,
});

const audio = () => FakeAudio.instances[FakeAudio.instances.length - 1];

beforeEach(() => {
  localStorage.clear();
  FakeAudio.instances = [];
  vi.stubGlobal('Audio', FakeAudio);
  setActivePinia(createPinia());
});

afterEach(() => vi.unstubAllGlobals());

describe('player store', () => {
  it('plays an episode on one shared audio element', async () => {
    const player = usePlayerStore();
    expect(await player.play(episode(1))).toBe(true);
    expect(player.isPlaying).toBe(true);
    expect(audio().src).toBe('https://example.org/1.mp3');
    await player.play(episode(2));
    expect(FakeAudio.instances).toHaveLength(1);
    expect(player.episode?.articleId).toBe(2);
  });

  it('saves progress on pause and resumes from it later', async () => {
    const player = usePlayerStore();
    await player.play(episode(1, { duration: 600 }));
    audio().loadMetadata(600);
    audio().tick(125.6);
    player.pause();
    expect(player.progressFor(1)).toMatchObject({ position: 125, duration: 600, done: false });
    expect(JSON.parse(localStorage.getItem('podcastProgress')!)['1'].position).toBe(125);

    await player.play(episode(2));
    // Switching back resumes at the saved position once metadata is known.
    await player.play(episode(1));
    audio().loadMetadata(600);
    expect(audio().currentTime).toBe(125);
  });

  it('marks an episode played near its end and restarts it from zero', async () => {
    const player = usePlayerStore();
    await player.play(episode(1));
    audio().loadMetadata(600);
    audio().tick(595);
    audio().dispatchEvent(new Event('ended'));
    expect(player.progressFor(1)).toMatchObject({ done: true, position: 0 });
    player.stop();
    await player.play(episode(1));
    audio().loadMetadata(600);
    expect(audio().currentTime).toBe(0);
  });

  it('starts at a requested position instead of the saved one', async () => {
    localStorage.setItem(
      'podcastProgress',
      JSON.stringify({ 1: { position: 50, duration: 600, done: false, at: 1 } })
    );
    setActivePinia(createPinia());
    const player = usePlayerStore();
    await player.play(episode(1), { startAt: 300 });
    audio().loadMetadata(600);
    expect(audio().currentTime).toBe(300);
  });

  it('remembers speed and volume and applies them to the audio', async () => {
    const player = usePlayerStore();
    player.setRate(1.5);
    player.setVolume(0.4);
    player.setRate(3); // not offered: ignored
    await player.play(episode(1));
    expect(audio().playbackRate).toBe(1.5);
    expect(audio().volume).toBe(0.4);
    expect(localStorage.getItem('podcastPlaybackRate')).toBe('1.5');
    player.cycleRate();
    expect(player.rate).toBe(1.75);

    setActivePinia(createPinia());
    expect(usePlayerStore().rate).toBe(1.75);
  });

  it('reports a failed start without changing the play state', async () => {
    const player = usePlayerStore();
    await player.play(episode(1));
    player.pause();
    audio().failNextPlay = true;
    expect(await player.resume()).toBe(false);
    expect(player.isPlaying).toBe(false);
    expect(player.error).toBe(true);
  });

  it('keeps at most 500 progress entries, dropping the oldest', async () => {
    const entries = Object.fromEntries(
      Array.from({ length: 500 }, (_, i) => [
        i + 100,
        { position: 1, duration: 10, done: false, at: i + 1 },
      ])
    );
    localStorage.setItem('podcastProgress', JSON.stringify(entries));
    setActivePinia(createPinia());
    const player = usePlayerStore();
    await player.play(episode(1));
    audio().tick(3);
    player.pause();
    const stored = JSON.parse(localStorage.getItem('podcastProgress')!);
    expect(Object.keys(stored)).toHaveLength(500);
    expect(stored['1']).toBeDefined();
    expect(stored['100']).toBeUndefined();
  });

  it('closes the player but keeps progress', async () => {
    const player = usePlayerStore();
    await player.play(episode(1));
    audio().loadMetadata(600);
    audio().tick(42);
    player.stop();
    expect(player.episode).toBeNull();
    expect(player.isPlaying).toBe(false);
    expect(player.progressFor(1)?.position).toBe(42);
  });

  it('ignores malformed stored data', () => {
    localStorage.setItem('podcastProgress', '[1,2');
    localStorage.setItem('podcastPlaybackRate', 'fast');
    setActivePinia(createPinia());
    const player = usePlayerStore();
    expect(player.progress).toEqual({});
    expect(player.rate).toBe(1);
  });

  it('tells apart articles that share one audio file', async () => {
    const player = usePlayerStore();
    const shared = 'https://example.org/same.mp3';
    await player.play(episode(1, { audioUrl: shared }));
    expect(player.isCurrent(shared, 1)).toBe(true);
    expect(player.isCurrent(shared, 2)).toBe(false);
    expect(player.isCurrent(shared)).toBe(true);
    // Playing the other article switches episodes rather than resuming.
    await player.play(episode(2, { audioUrl: shared }));
    expect(player.episode?.articleId).toBe(2);
  });
});
