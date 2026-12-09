<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import {
  PhCheckSquare,
  PhClockCountdown,
  PhImageBroken,
  PhPlay,
  PhSquare,
  PhStar,
} from '@phosphor-icons/vue';
import FeedIcon from '@/components/common/FeedIcon.vue';
import { useAppStore } from '@/stores/app';
import { useArticleDateFormat } from '@/composables/article/useArticleDateFormat';
import { getProxiedMediaUrl, isMediaCacheEnabled } from '@/utils/mediaProxy';
import { extractYouTubeVideoId, getYouTubeThumbnailUrl, isYouTubeArticle } from '@/utils/youtube';
import { isBilibiliArticle } from '@/utils/bilibili';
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
}>();

const { t } = useI18n();
const store = useAppStore();
const { formatArticleDate, formatArticleDateTime } = useArticleDateFormat();

const feed = computed(() => store.feedMap.get(props.article.feed_id));
const channel = computed(
  () => props.article.author?.trim() || props.article.feed_title || feed.value?.title || ''
);

const platform = computed(() => {
  if (isYouTubeArticle(props.article)) return { label: 'YouTube', icon: 'youtube' };
  if (isBilibiliArticle(props.article)) return { label: 'Bilibili', icon: 'bilibili' };
  return null;
});

const mediaCacheEnabled = ref(false);
onMounted(() => {
  void isMediaCacheEnabled().then((enabled) => (mediaCacheEnabled.value = enabled));
});

// The feed's thumbnail, or YouTube's own when the feed gives none.
const thumbnail = computed(() => {
  let url = props.article.image_url || '';
  if (!url && isYouTubeArticle(props.article)) {
    const id = extractYouTubeVideoId(props.article.video_url || '');
    if (id) url = getYouTubeThumbnailUrl(id, 'high');
  }
  if (!url) return '';
  return mediaCacheEnabled.value ? getProxiedMediaUrl(url, props.article.url) : url;
});

const failed = ref(false);
const attempt = ref(0);
const thumbnailSrc = computed(() => {
  const url = thumbnail.value;
  if (!attempt.value || !url) return url;
  return `${url}${url.includes('?') ? '&' : '?'}mrrss_retry=${attempt.value}`;
});
watch(thumbnail, () => {
  failed.value = false;
  attempt.value = 0;
});
function retryThumbnail() {
  failed.value = false;
  attempt.value += 1;
}

const duration = computed(() => formatMediaDuration(props.article.duration));

const excerpt = computed(() =>
  formatArticleExcerpt(props.article.original_summary || '', props.article.title, 140)
);
</script>

<template>
  <article
    :ref="(el) => emit('observeElement', el as Element | null)"
    :data-article-id="article.id"
    class="video-card"
    :class="{ 'is-read': article.is_read, 'is-active': isActive, 'is-selected': selected }"
    @click="emit('click', $event)"
    @contextmenu="emit('contextmenu', $event)"
  >
    <div class="video-card__thumb">
      <div v-if="!thumbnail" class="video-card__placeholder">
        <PhPlay :size="28" weight="fill" aria-hidden="true" />
        <span>{{ t('article.video.noThumbnail') }}</span>
      </div>
      <div v-else-if="failed" class="video-card__placeholder" role="status">
        <PhImageBroken :size="26" aria-hidden="true" />
        <span>{{ t('article.social.imageFailed') }}</span>
        <button type="button" class="video-card__retry" @click.stop="retryThumbnail">
          {{ t('article.social.retryImage') }}
        </button>
      </div>
      <img
        v-else
        :src="thumbnailSrc"
        alt=""
        loading="lazy"
        decoding="async"
        referrerpolicy="no-referrer"
        @error="failed = true"
      />
      <span v-if="thumbnail && !failed" class="video-card__play" aria-hidden="true">
        <PhPlay :size="22" weight="fill" />
      </span>
      <span v-if="duration && thumbnail && !failed" class="video-card__duration">{{
        duration
      }}</span>
      <span v-if="platform" class="video-card__platform">
        <img :src="`/assets/video_icons/${platform.icon}.svg`" alt="" class="size-3.5" />
        {{ platform.label }}
      </span>
      <span v-if="selectionMode" class="video-card__select" aria-hidden="true">
        <PhCheckSquare v-if="selected" :size="20" weight="fill" />
        <PhSquare v-else :size="20" />
      </span>
      <div class="video-card__quick" @click.stop>
        <button
          type="button"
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
          :class="{ 'is-on': article.is_favorite }"
          @click="emit('action', 'toggleFavorite')"
        >
          <PhStar :size="16" :weight="article.is_favorite ? 'fill' : 'regular'" />
        </button>
        <button
          type="button"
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
          :class="{ 'is-on': article.is_read_later }"
          @click="emit('action', 'toggleReadLater')"
        >
          <PhClockCountdown :size="16" :weight="article.is_read_later ? 'fill' : 'regular'" />
        </button>
      </div>
    </div>

    <div class="video-card__meta">
      <div class="video-card__avatar" aria-hidden="true">
        <FeedIcon v-if="feed" :feed="feed" class="size-full" />
      </div>
      <div class="min-w-0 flex-1">
        <h3 class="video-card__title" :title="article.title">
          <span v-if="!article.is_read" class="video-card__unread" aria-hidden="true"></span>
          {{ article.title }}
        </h3>
        <p class="video-card__channel" :title="channel">{{ channel }}</p>
        <time
          class="video-card__time"
          :datetime="article.published_at"
          :title="formatArticleDateTime(article.published_at)"
        >
          {{ formatArticleDate(article.published_at) }}
        </time>
        <p v-if="excerpt" class="video-card__excerpt">{{ excerpt }}</p>
      </div>
    </div>
  </article>
</template>

<style scoped>
@reference "../../style.css";

.video-card {
  position: relative;
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 0.625rem;
  padding: 0.375rem;
  border-radius: var(--radius-xl);
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-standard);
}

.video-card:hover {
  background-color: var(--surface-hover);
}

.video-card.is-active,
.video-card.is-selected {
  background-color: var(--surface-selected);
}

.video-card__thumb {
  position: relative;
  aspect-ratio: 16 / 9;
  overflow: hidden;
  border-radius: var(--radius-lg);
  background-color: var(--surface-sunken);
}

.video-card__thumb > img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  transition: transform var(--duration-slow) var(--ease-standard);
}

.video-card:hover .video-card__thumb > img {
  transform: scale(1.03);
}

.video-card__placeholder {
  display: flex;
  height: 100%;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 0.25rem;
  font-size: 0.75rem;
  color: var(--text-tertiary);
}

.video-card__retry {
  padding: 0.15rem 0.5rem;
  border-radius: var(--radius-sm);
  font-weight: 500;
  color: var(--accent-color);
}

.video-card__retry:hover {
  background-color: var(--surface-hover);
}

.video-card__play {
  position: absolute;
  left: 50%;
  top: 50%;
  display: grid;
  width: 3rem;
  height: 3rem;
  place-items: center;
  border-radius: 9999px;
  background: rgb(0 0 0 / 55%);
  color: #fff;
  opacity: 0;
  transform: translate(-50%, -50%) scale(0.9);
  transition:
    opacity var(--duration-fast) var(--ease-standard),
    transform var(--duration-fast) var(--ease-standard);
}

.video-card:hover .video-card__play {
  opacity: 1;
  transform: translate(-50%, -50%) scale(1);
}

.video-card__platform {
  position: absolute;
  left: 0.5rem;
  bottom: 0.5rem;
  display: inline-flex;
  align-items: center;
  gap: 0.3rem;
  padding: 0.15rem 0.45rem;
  border-radius: var(--radius-sm);
  background: rgb(0 0 0 / 65%);
  font-size: 0.6875rem;
  font-weight: 600;
  color: #fff;
}

.video-card__duration {
  position: absolute;
  right: 0.5rem;
  bottom: 0.5rem;
  padding: 0.1rem 0.4rem;
  border-radius: var(--radius-xs);
  background: rgb(0 0 0 / 75%);
  font-size: 0.75rem;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  color: #fff;
}

.video-card__select {
  position: absolute;
  left: 0.5rem;
  top: 0.5rem;
  color: #fff;
  filter: drop-shadow(0 1px 2px rgb(0 0 0 / 60%));
}

.video-card__quick {
  position: absolute;
  right: 0.5rem;
  top: 0.5rem;
  display: flex;
  gap: 0.25rem;
  opacity: 0;
  transition: opacity var(--duration-fast) var(--ease-standard);
}

.video-card:hover .video-card__quick,
.video-card__quick:focus-within {
  opacity: 1;
}

.video-card__quick button {
  display: grid;
  width: 1.875rem;
  height: 1.875rem;
  place-items: center;
  border-radius: 9999px;
  background: rgb(0 0 0 / 55%);
  color: #fff;
}

.video-card__quick button:hover {
  background: rgb(0 0 0 / 75%);
}

.video-card__quick button.is-on {
  opacity: 1;
  color: #facc15;
}

.video-card__meta {
  display: flex;
  gap: 0.625rem;
  padding: 0 0.125rem 0.25rem;
}

.video-card__avatar {
  width: 2.25rem;
  height: 2.25rem;
  flex-shrink: 0;
  overflow: hidden;
  border-radius: 9999px;
  background-color: var(--surface-sunken);
}

.video-card__title {
  display: -webkit-box;
  overflow: hidden;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  margin: 0;
  font-size: 0.9375rem;
  font-weight: 600;
  line-height: 1.35;
  color: var(--text-primary);
}

.video-card.is-read .video-card__title {
  font-weight: 500;
  color: var(--text-secondary);
}

.video-card__unread {
  display: inline-block;
  width: 0.45rem;
  height: 0.45rem;
  margin-inline-end: 0.3rem;
  vertical-align: 0.15em;
  border-radius: 9999px;
  background-color: var(--accent-color);
}

.video-card__channel {
  margin: 0.25rem 0 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 0.8125rem;
  color: var(--text-secondary);
}

.video-card__time {
  font-size: 0.8125rem;
  color: var(--text-tertiary);
  font-variant-numeric: tabular-nums;
}

.video-card__excerpt {
  display: -webkit-box;
  overflow: hidden;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  margin: 0.25rem 0 0;
  font-size: 0.8125rem;
  line-height: 1.45;
  color: var(--text-tertiary);
}
</style>
