<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import {
  PhCheck,
  PhCheckSquare,
  PhClockCountdown,
  PhHeadphones,
  PhPause,
  PhPlay,
  PhSquare,
  PhStar,
} from '@phosphor-icons/vue';
import FeedIcon from '@/components/common/FeedIcon.vue';
import { useAppStore } from '@/stores/app';
import { usePlayerStore } from '@/stores/player';
import { useArticleDateFormat } from '@/composables/article/useArticleDateFormat';
import { getProxiedMediaUrl, isMediaCacheEnabled } from '@/utils/mediaProxy';
import { formatArticleExcerpt } from '@/utils/articleExcerpt';
import { formatMediaDuration } from '@/utils/mediaDuration';
import type { Article } from '@/types/models';

const props = defineProps<{
  article: Article;
  isActive?: boolean;
  selectionMode?: boolean;
  selected?: boolean;
}>();

const emit = defineEmits<{
  click: [event: MouseEvent];
  contextmenu: [event: MouseEvent];
  observeElement: [element: Element | null];
  action: [action: string];
  play: [];
}>();

const { t } = useI18n();
const store = useAppStore();
const player = usePlayerStore();
const { formatArticleDate, formatArticleDateTime } = useArticleDateFormat();

const feed = computed(() => store.feedMap.get(props.article.feed_id));
const showTitle = computed(() => props.article.feed_title || feed.value?.title || '');

const mediaCacheEnabled = ref(false);
onMounted(() => {
  void isMediaCacheEnabled().then((enabled) => (mediaCacheEnabled.value = enabled));
});
const coverFailed = ref(false);
const cover = computed(() => {
  const url = props.article.image_url || '';
  if (!url) return '';
  return mediaCacheEnabled.value ? getProxiedMediaUrl(url, props.article.url) : url;
});

const isCurrent = computed(() => player.isCurrent(props.article.audio_url, props.article.id));
const isPlaying = computed(() => isCurrent.value && player.isPlaying);
const saved = computed(() => player.progressFor(props.article.id));

// Live position for the episode in the player, saved progress otherwise.
const length = computed(
  () => (isCurrent.value && player.duration) || props.article.duration || saved.value?.duration || 0
);
const position = computed(() =>
  isCurrent.value ? player.currentTime : saved.value && !saved.value.done ? saved.value.position : 0
);
// Played to the end, including an episode that just finished in the player.
const isDone = computed(() => !!saved.value?.done && !isPlaying.value);
const started = computed(() => position.value > 0 && !isDone.value);
const progress = computed(() =>
  length.value ? Math.min(100, (position.value / length.value) * 100) : 0
);

const playLabel = computed(() => {
  if (isPlaying.value) return t('article.podcast.pause');
  if (isDone.value) return t('article.podcast.played');
  if (started.value && length.value) {
    return t('article.podcast.remaining', {
      time: formatMediaDuration(length.value - position.value),
    });
  }
  return formatMediaDuration(length.value) || t('article.podcast.play');
});

const excerpt = computed(() =>
  formatArticleExcerpt(props.article.original_summary || '', props.article.title, 180)
);

function onPlayClick() {
  if (isCurrent.value) void player.toggle();
  else emit('play');
}
</script>

<template>
  <article
    :ref="(el) => emit('observeElement', el as Element | null)"
    :data-article-id="article.id"
    class="episode"
    :class="{ 'is-read': article.is_read, 'is-active': isActive, 'is-selected': selected }"
    @click="emit('click', $event)"
    @contextmenu="emit('contextmenu', $event)"
  >
    <span v-if="selectionMode" class="episode__select" aria-hidden="true">
      <PhCheckSquare v-if="selected" :size="19" weight="fill" />
      <PhSquare v-else :size="19" />
    </span>
    <div class="episode__cover" aria-hidden="true">
      <img
        v-if="cover && !coverFailed"
        :src="cover"
        alt=""
        loading="lazy"
        @error="coverFailed = true"
      />
      <FeedIcon v-else-if="feed" :feed="feed" class="size-8" />
      <PhHeadphones v-else :size="24" />
    </div>

    <div class="min-w-0 flex-1">
      <p class="episode__show">
        <span class="truncate">{{ showTitle }}</span>
        <span aria-hidden="true">·</span>
        <time :datetime="article.published_at" :title="formatArticleDateTime(article.published_at)">
          {{ formatArticleDate(article.published_at) }}
        </time>
      </p>
      <h3 class="episode__title" :title="article.title">
        <span v-if="!article.is_read" class="episode__unread" aria-hidden="true"></span>
        {{ article.title }}
      </h3>
      <p v-if="excerpt" class="episode__excerpt">{{ excerpt }}</p>

      <div class="episode__actions" @click.stop>
        <button
          type="button"
          class="episode__play"
          :class="{ 'is-playing': isPlaying, 'is-done': isDone }"
          :aria-label="`${isPlaying ? t('article.podcast.pause') : t('article.podcast.play')}: ${article.title}`"
          @click="onPlayClick"
        >
          <PhPause v-if="isPlaying" :size="14" weight="fill" aria-hidden="true" />
          <PhCheck v-else-if="isDone" :size="14" weight="bold" aria-hidden="true" />
          <PhPlay v-else :size="14" weight="fill" aria-hidden="true" />
          <span>{{ playLabel }}</span>
        </button>
        <span v-if="started" class="episode__progress" aria-hidden="true">
          <span :style="{ width: `${progress}%` }"></span>
        </span>
        <span class="flex-1"></span>
        <button
          type="button"
          class="episode__icon"
          :class="{ 'is-on': article.is_favorite }"
          :aria-pressed="article.is_favorite"
          :aria-label="
            article.is_favorite
              ? t('article.action.removeFromFavorites')
              : t('article.action.addToFavorite')
          "
          :title="
            article.is_favorite
              ? t('article.action.removeFromFavorites')
              : t('article.action.addToFavorite')
          "
          @click="emit('action', 'toggleFavorite')"
        >
          <PhStar :size="16" :weight="article.is_favorite ? 'fill' : 'regular'" />
        </button>
        <button
          type="button"
          class="episode__icon"
          :class="{ 'is-on': article.is_read_later }"
          :aria-pressed="article.is_read_later"
          :aria-label="
            article.is_read_later
              ? t('article.action.removeFromReadLater')
              : t('article.action.addToReadLater')
          "
          :title="
            article.is_read_later
              ? t('article.action.removeFromReadLater')
              : t('article.action.addToReadLater')
          "
          @click="emit('action', 'toggleReadLater')"
        >
          <PhClockCountdown :size="16" :weight="article.is_read_later ? 'fill' : 'regular'" />
        </button>
      </div>
    </div>
  </article>
</template>

<style scoped>
@reference "../../style.css";

.episode {
  display: flex;
  gap: 1rem;
  padding: 1rem 1.25rem;
  border-bottom: 1px solid var(--line-subtle);
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-standard);
}

.episode:hover {
  background-color: var(--surface-hover);
}

.episode.is-active,
.episode.is-selected {
  background-color: var(--surface-selected);
}

.episode__select {
  padding-top: 1.75rem;
  color: var(--accent-color);
}

.episode__cover {
  display: grid;
  width: 4.5rem;
  height: 4.5rem;
  flex-shrink: 0;
  place-items: center;
  overflow: hidden;
  border-radius: var(--radius-lg);
  background-color: var(--surface-selected);
  color: var(--accent-color);
}

.episode__cover img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.episode__show {
  display: flex;
  min-width: 0;
  gap: 0.375rem;
  margin: 0;
  font-size: 0.75rem;
  color: var(--text-secondary);
}

.episode__show time {
  flex-shrink: 0;
  color: var(--text-tertiary);
}

.episode__title {
  display: -webkit-box;
  overflow: hidden;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  margin: 0.25rem 0 0;
  font-size: 0.9375rem;
  font-weight: 600;
  line-height: 1.35;
  color: var(--text-primary);
}

.episode.is-read .episode__title {
  font-weight: 500;
  color: var(--text-secondary);
}

.episode__unread {
  display: inline-block;
  width: 0.45rem;
  height: 0.45rem;
  margin-inline-end: 0.3rem;
  vertical-align: 0.15em;
  border-radius: 9999px;
  background-color: var(--accent-color);
}

.episode__excerpt {
  display: -webkit-box;
  overflow: hidden;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  margin: 0.25rem 0 0;
  font-size: 0.8125rem;
  line-height: 1.45;
  color: var(--text-tertiary);
}

.episode__actions {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  margin-top: 0.625rem;
}

.episode__play {
  display: inline-flex;
  height: 1.875rem;
  align-items: center;
  gap: 0.375rem;
  padding: 0 0.75rem;
  border-radius: 9999px;
  background-color: var(--surface-selected);
  font-size: 0.8125rem;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  color: var(--accent-color);
  transition: background-color var(--duration-fast) var(--ease-standard);
}

.episode__play:hover {
  background-color: var(--surface-selected-strong);
}

.episode__play.is-playing {
  background-color: var(--accent-fill, var(--accent-color));
  color: var(--text-on-accent);
}

.episode__play.is-done {
  background-color: var(--surface-active);
  color: var(--text-secondary);
}

.episode__progress {
  position: relative;
  width: 4rem;
  height: 0.25rem;
  overflow: hidden;
  border-radius: 9999px;
  background-color: var(--surface-active);
}

.episode__progress span {
  position: absolute;
  inset: 0 auto 0 0;
  background-color: var(--accent-color);
}

.episode__icon {
  display: grid;
  width: 1.875rem;
  height: 1.875rem;
  place-items: center;
  border-radius: 9999px;
  color: var(--text-tertiary);
}

.episode__icon:hover {
  background-color: var(--surface-active);
  color: var(--text-primary);
}

.episode__icon.is-on {
  color: var(--accent-color);
}
</style>
