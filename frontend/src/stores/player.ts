import { defineStore } from 'pinia';
import { computed, ref, shallowRef } from 'vue';

/** An episode the global player can play. */
export interface PlayerEpisode {
  articleId: number;
  audioUrl: string;
  title: string;
  showTitle?: string;
  coverUrl?: string;
  /** Length in seconds stated by the feed, used until the audio reports its own. */
  duration?: number;
}

export interface EpisodeProgress {
  /** Last position in seconds. */
  position: number;
  /** Length in seconds when known. */
  duration: number;
  /** Played to the end. */
  done: boolean;
  /** Last update, ms since epoch; used to drop the oldest entries. */
  at: number;
}

export const PLAYBACK_RATES = [0.75, 1, 1.25, 1.5, 1.75, 2] as const;
const PROGRESS_KEY = 'podcastProgress';
const RATE_KEY = 'podcastPlaybackRate';
const VOLUME_KEY = 'podcastVolume';
const MAX_PROGRESS_ENTRIES = 500;
/** Within this many seconds of the end an episode counts as played. */
const DONE_THRESHOLD = 15;
/** Progress is written at most this often while playing. */
const SAVE_INTERVAL_MS = 5000;

function readProgress(): Record<string, EpisodeProgress> {
  try {
    const data = JSON.parse(localStorage.getItem(PROGRESS_KEY) || '{}');
    return data && typeof data === 'object' && !Array.isArray(data) ? data : {};
  } catch {
    return {};
  }
}

function readNumber(key: string, fallback: number, valid: (n: number) => boolean): number {
  const value = Number(localStorage.getItem(key));
  return localStorage.getItem(key) !== null && valid(value) ? value : fallback;
}

/**
 * The app's single audio player. One <audio> element is shared by the mini
 * player and every in-article player, so playback continues while the user
 * moves between articles and views.
 */
export const usePlayerStore = defineStore('player', () => {
  const episode = shallowRef<PlayerEpisode | null>(null);
  const isPlaying = ref(false);
  const isLoading = ref(false);
  const currentTime = ref(0);
  const duration = ref(0);
  const buffered = ref(0);
  const error = ref(false);
  const rate = ref(
    readNumber(RATE_KEY, 1, (n) => (PLAYBACK_RATES as readonly number[]).includes(n))
  );
  const volume = ref(readNumber(VOLUME_KEY, 1, (n) => n >= 0 && n <= 1));
  const progress = ref<Record<string, EpisodeProgress>>(readProgress());

  let audio: HTMLAudioElement | null = null;
  let lastSave = 0;
  let pendingSeek: number | null = null;

  function persistProgress() {
    const entries = Object.entries(progress.value);
    if (entries.length > MAX_PROGRESS_ENTRIES) {
      entries.sort(([, a], [, b]) => b.at - a.at);
      progress.value = Object.fromEntries(entries.slice(0, MAX_PROGRESS_ENTRIES));
    }
    try {
      localStorage.setItem(PROGRESS_KEY, JSON.stringify(progress.value));
    } catch {
      // Storage full or unavailable: progress stays in memory for this session.
    }
  }

  function recordProgress(force = false) {
    const current = episode.value;
    if (!current) return;
    const now = Date.now();
    if (!force && now - lastSave < SAVE_INTERVAL_MS) return;
    lastSave = now;
    const length = duration.value || current.duration || 0;
    const done = length > 0 && currentTime.value >= length - DONE_THRESHOLD;
    progress.value = {
      ...progress.value,
      [current.articleId]: {
        position: done ? 0 : Math.floor(currentTime.value),
        duration: Math.floor(length),
        done,
        at: now,
      },
    };
    persistProgress();
  }

  function progressFor(articleId: number): EpisodeProgress | undefined {
    return progress.value[articleId];
  }

  function updateBuffered() {
    if (!audio || !audio.duration || !audio.buffered.length) return;
    buffered.value = (audio.buffered.end(audio.buffered.length - 1) / audio.duration) * 100;
  }

  function ensureAudio(): HTMLAudioElement {
    if (audio) return audio;
    audio = new Audio();
    audio.preload = 'metadata';
    audio.addEventListener('play', () => {
      isPlaying.value = true;
      error.value = false;
    });
    audio.addEventListener('playing', () => (isLoading.value = false));
    audio.addEventListener('pause', () => {
      isPlaying.value = false;
      isLoading.value = false;
      recordProgress(true);
    });
    audio.addEventListener('waiting', () => (isLoading.value = true));
    audio.addEventListener('canplay', () => (isLoading.value = false));
    audio.addEventListener('timeupdate', () => {
      currentTime.value = audio!.currentTime;
      updateBuffered();
      recordProgress();
    });
    audio.addEventListener('progress', updateBuffered);
    audio.addEventListener('loadedmetadata', () => {
      if (Number.isFinite(audio!.duration)) duration.value = audio!.duration;
      if (pendingSeek !== null) {
        audio!.currentTime = Math.min(pendingSeek, audio!.duration || pendingSeek);
        pendingSeek = null;
      }
    });
    audio.addEventListener('seeked', () => recordProgress(true));
    audio.addEventListener('ended', () => {
      isPlaying.value = false;
      currentTime.value = duration.value;
      recordProgress(true);
    });
    audio.addEventListener('error', () => {
      isPlaying.value = false;
      isLoading.value = false;
      error.value = true;
    });
    return audio;
  }

  function updateMediaSession() {
    const current = episode.value;
    if (!('mediaSession' in navigator) || !current) return;
    try {
      navigator.mediaSession.metadata = new MediaMetadata({
        title: current.title,
        artist: current.showTitle || '',
        artwork: current.coverUrl ? [{ src: current.coverUrl }] : [],
      });
      navigator.mediaSession.setActionHandler('play', () => void resume());
      navigator.mediaSession.setActionHandler('pause', () => pause());
      navigator.mediaSession.setActionHandler('seekbackward', () => skip(-15));
      navigator.mediaSession.setActionHandler('seekforward', () => skip(30));
    } catch {
      // Media Session is optional; some web views reject parts of it.
    }
  }

  /**
   * Plays an episode. A different episode replaces the current one and
   * resumes from its saved position unless `startAt` is given.
   */
  async function play(next: PlayerEpisode, options: { startAt?: number } = {}): Promise<boolean> {
    const el = ensureAudio();
    const isSame =
      episode.value?.audioUrl === next.audioUrl && episode.value.articleId === next.articleId;
    if (!isSame) {
      if (episode.value) recordProgress(true);
      episode.value = next;
      currentTime.value = 0;
      duration.value = next.duration || 0;
      buffered.value = 0;
      error.value = false;
      const saved = progressFor(next.articleId);
      pendingSeek = options.startAt ?? (saved && !saved.done ? saved.position : null);
      el.src = next.audioUrl;
      el.playbackRate = rate.value;
      el.volume = volume.value;
      updateMediaSession();
    } else if (options.startAt !== undefined) {
      seek(options.startAt);
    }
    isLoading.value = true;
    try {
      await el.play();
      el.playbackRate = rate.value;
      return true;
    } catch {
      isLoading.value = false;
      error.value = true;
      return false;
    }
  }

  async function resume(): Promise<boolean> {
    if (!episode.value) return false;
    return play(episode.value);
  }

  function pause() {
    audio?.pause();
  }

  async function toggle(): Promise<void> {
    if (isPlaying.value) pause();
    else await resume();
  }

  function seek(seconds: number) {
    if (!audio || !episode.value) return;
    const length = duration.value || Infinity;
    const target = Math.max(0, Math.min(seconds, length));
    if (audio.readyState >= 1) audio.currentTime = target;
    else pendingSeek = target;
    currentTime.value = target;
  }

  function skip(delta: number) {
    seek(currentTime.value + delta);
  }

  function setRate(next: number) {
    if (!(PLAYBACK_RATES as readonly number[]).includes(next)) return;
    rate.value = next;
    localStorage.setItem(RATE_KEY, String(next));
    if (audio) audio.playbackRate = next;
  }

  function cycleRate() {
    const index = PLAYBACK_RATES.indexOf(rate.value as (typeof PLAYBACK_RATES)[number]);
    setRate(PLAYBACK_RATES[(index + 1) % PLAYBACK_RATES.length]);
  }

  function setVolume(next: number) {
    volume.value = Math.max(0, Math.min(1, next));
    localStorage.setItem(VOLUME_KEY, String(volume.value));
    if (audio) audio.volume = volume.value;
  }

  /** Stops playback and closes the player, keeping the episode's progress. */
  function stop() {
    if (episode.value) recordProgress(true);
    audio?.pause();
    if (audio) audio.removeAttribute('src');
    episode.value = null;
    isPlaying.value = false;
    isLoading.value = false;
    currentTime.value = 0;
    duration.value = 0;
    if ('mediaSession' in navigator) navigator.mediaSession.metadata = null;
  }

  /**
   * Whether an episode is the one loaded in the player. Episodes are told
   * apart by article, since several articles can share an audio file.
   */
  function isCurrent(audioUrl: string | undefined, articleId?: number): boolean {
    const current = episode.value;
    if (!current || !audioUrl || current.audioUrl !== audioUrl) return false;
    return articleId === undefined || current.articleId < 0 || current.articleId === articleId;
  }

  const progressPercent = computed(() =>
    duration.value ? Math.min(100, (currentTime.value / duration.value) * 100) : 0
  );

  return {
    episode,
    isPlaying,
    isLoading,
    currentTime,
    duration,
    buffered,
    error,
    rate,
    volume,
    progress,
    progressPercent,
    play,
    resume,
    pause,
    toggle,
    seek,
    skip,
    setRate,
    cycleRate,
    setVolume,
    stop,
    isCurrent,
    progressFor,
  };
});
