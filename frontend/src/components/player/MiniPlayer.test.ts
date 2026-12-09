import { beforeEach, describe, expect, it, vi } from 'vitest';
import { mount } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import MiniPlayer from './MiniPlayer.vue';
import PodcastEpisodeItem from '../article/PodcastEpisodeItem.vue';
import AudioPlayer from '../article/parts/AudioPlayer.vue';
import { usePlayerStore } from '@/stores/player';
import type { Article } from '@/types/models';

vi.mock('vue-i18n', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-i18n')>()),
  useI18n: () => ({
    locale: { value: 'en' },
    t: (key: string, params?: Record<string, unknown>) =>
      params ? `${key}:${JSON.stringify(params)}` : key,
  }),
}));
vi.mock('@/utils/mediaProxy', () => ({
  isMediaCacheEnabled: () => Promise.resolve(false),
  getProxiedMediaUrl: (url: string) => url,
}));

class SilentAudio extends EventTarget {
  src = '';
  currentTime = 0;
  duration = NaN;
  readyState = 0;
  playbackRate = 1;
  volume = 1;
  preload = '';
  buffered = { length: 0, end: () => 0 };
  async play() {
    this.dispatchEvent(new Event('play'));
  }
  pause() {
    this.dispatchEvent(new Event('pause'));
  }
  removeAttribute() {}
}

const article = {
  id: 7,
  feed_id: 1,
  feed_title: 'Show',
  title: 'Episode seven',
  url: 'https://example.org/7',
  audio_url: 'https://example.org/7.mp3',
  duration: 2400,
  published_at: '2026-12-01T00:00:00Z',
  is_read: false,
  is_favorite: false,
  is_read_later: false,
} as Article;

beforeEach(() => {
  localStorage.clear();
  vi.stubGlobal('Audio', SilentAudio);
  setActivePinia(createPinia());
});

describe('PodcastEpisodeItem', () => {
  it('labels the play button with length, remaining time or played state', async () => {
    const player = usePlayerStore();
    const wrapper = mount(PodcastEpisodeItem, { props: { article } });
    expect(wrapper.get('.episode__play').text()).toBe('40:00');

    player.progress = { 7: { position: 600, duration: 2400, done: false, at: 1 } };
    await wrapper.vm.$nextTick();
    expect(wrapper.get('.episode__play').text()).toContain('"time":"30:00"');
    expect(wrapper.find('.episode__progress').exists()).toBe(true);

    player.progress = { 7: { position: 0, duration: 2400, done: true, at: 2 } };
    await wrapper.vm.$nextTick();
    expect(wrapper.get('.episode__play').text()).toBe('article.podcast.played');
  });

  it('shows an episode that just finished in the player as played', async () => {
    const player = usePlayerStore();
    const wrapper = mount(PodcastEpisodeItem, { props: { article } });
    await player.play({ articleId: 7, audioUrl: article.audio_url!, title: article.title });
    player.pause();
    player.progress = { 7: { position: 0, duration: 2400, done: true, at: 3 } };
    await wrapper.vm.$nextTick();
    expect(wrapper.get('.episode__play').text()).toBe('article.podcast.played');
    expect(wrapper.find('.episode__progress').exists()).toBe(false);
  });

  it('asks to play without opening the episode, and pauses when it is playing', async () => {
    const player = usePlayerStore();
    const wrapper = mount(PodcastEpisodeItem, { props: { article } });
    await wrapper.get('.episode__play').trigger('click');
    expect(wrapper.emitted('play')).toHaveLength(1);
    expect(wrapper.emitted('click')).toBeUndefined();

    await player.play({ articleId: 7, audioUrl: article.audio_url!, title: article.title });
    await wrapper.vm.$nextTick();
    expect(wrapper.get('.episode__play').classes()).toContain('is-playing');
    await wrapper.get('.episode__play').trigger('click');
    expect(player.isPlaying).toBe(false);
    expect(wrapper.emitted('play')).toHaveLength(1);
  });
});

describe('AudioPlayer in an article', () => {
  it('shows saved progress and hands the episode to the app-wide player', async () => {
    const player = usePlayerStore();
    player.progress = { 7: { position: 90, duration: 2400, done: false, at: 1 } };
    const wrapper = mount(AudioPlayer, {
      props: {
        audioUrl: article.audio_url!,
        articleTitle: article.title,
        articleId: 7,
        duration: 2400,
        sourceTitle: 'Show',
      },
    });
    expect(wrapper.text()).toContain('1:30');
    expect(wrapper.text()).toContain('40:00');
    expect(wrapper.find('audio').exists()).toBe(false);

    await wrapper.get('button[aria-label="article.audioPlayer.play"]').trigger('click');
    expect(player.episode).toMatchObject({
      articleId: 7,
      title: 'Episode seven',
      showTitle: 'Show',
    });
    expect(player.isPlaying).toBe(true);
  });
});

describe('MiniPlayer', () => {
  it('appears while an episode is loaded and closes it', async () => {
    const player = usePlayerStore();
    const wrapper = mount(MiniPlayer);
    expect(wrapper.find('.mini-player').exists()).toBe(false);

    await player.play({
      articleId: 7,
      audioUrl: article.audio_url!,
      title: 'Episode seven',
      showTitle: 'Show',
    });
    await wrapper.vm.$nextTick();
    expect(wrapper.get('.mini-player__title').text()).toBe('Episode seven');

    const opened = vi.fn();
    window.addEventListener('open-podcast-episode', opened);
    await wrapper.get('.mini-player__title').trigger('click');
    expect((opened.mock.calls[0][0] as CustomEvent).detail).toEqual({ articleId: 7 });
    window.removeEventListener('open-podcast-episode', opened);

    await wrapper.get('.mini-player__close').trigger('click');
    expect(player.episode).toBeNull();
  });
});
