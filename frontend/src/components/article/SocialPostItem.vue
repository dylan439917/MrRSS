<script setup lang="ts">
/* eslint-disable vue/no-v-html -- bodyHtml is sanitised by parseSocialPost */
import { computed, nextTick, onMounted, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import {
  PhArrowSquareOut,
  PhArrowsOut,
  PhCheckSquare,
  PhCircle,
  PhClockCountdown,
  PhImageBroken,
  PhLinkSimple,
  PhSquare,
  PhStar,
} from '@phosphor-icons/vue';
import FeedIcon from '@/components/common/FeedIcon.vue';
import { useAppStore } from '@/stores/app';
import { useArticleDateFormat } from '@/composables/article/useArticleDateFormat';
import { useArticleHoverRead } from '@/composables/article/useArticleHoverRead';
import { getProxiedMediaUrl, isMediaCacheEnabled, proxyImagesInHtml } from '@/utils/mediaProxy';
import { openInBrowser } from '@/utils/browser';
import { imageGridLayout, parseSocialPost } from '@/utils/socialPost';
import type { Article } from '@/types/models';

const props = defineProps<{
  article: Article;
  isActive?: boolean;
  disabled?: boolean;
  selectionMode?: boolean;
  selected?: boolean;
}>();

const emit = defineEmits<{
  click: [event: MouseEvent];
  contextmenu: [event: MouseEvent];
  observeElement: [element: Element | null];
  hoverMarkAsRead: [articleId: number];
  action: [action: string];
  openImages: [images: string[], index: number];
}>();

const { t } = useI18n();
const store = useAppStore();
const { formatArticleDate, formatArticleDateTime } = useArticleDateFormat();

const feed = computed(() => store.feedMap.get(props.article.feed_id));
const feedTitle = computed(() => props.article.feed_title || feed.value?.title || '');
const authorName = computed(() => props.article.author?.trim() || feedTitle.value);
const showFeedTitle = computed(
  () => !!feedTitle.value && authorName.value.toLowerCase() !== feedTitle.value.toLowerCase()
);

const mediaCacheEnabled = ref(false);
const post = computed(() => parseSocialPost(props.article.original_summary, props.article.title));
const bodyHtml = computed(() =>
  mediaCacheEnabled.value
    ? proxyImagesInHtml(post.value.bodyHtml, props.article.url)
    : post.value.bodyHtml
);
const imageUrls = computed(() =>
  post.value.images.map((src) =>
    mediaCacheEnabled.value ? getProxiedMediaUrl(src, props.article.url) : src
  )
);
const grid = computed(() => imageGridLayout(imageUrls.value.length));
const hiddenImages = computed(() => imageUrls.value.length - grid.value.shown);

// Image failures are tracked per URL; retrying adds a cache-busting attempt count.
const failed = ref(new Set<string>());
const attempts = ref(new Map<string, number>());
function imageSrc(url: string): string {
  const attempt = attempts.value.get(url) || 0;
  if (!attempt) return url;
  return `${url}${url.includes('?') ? '&' : '?'}mrrss_retry=${attempt}`;
}
function onImageError(url: string) {
  failed.value = new Set(failed.value).add(url);
}
function retryImage(url: string) {
  const next = new Set(failed.value);
  next.delete(url);
  failed.value = next;
  attempts.value = new Map(attempts.value).set(url, (attempts.value.get(url) || 0) + 1);
}

// Long posts are clamped until expanded.
const bodyRef = ref<HTMLElement | null>(null);
const expanded = ref(false);
const overflowing = ref(false);
async function measureOverflow() {
  await nextTick();
  const el = bodyRef.value;
  overflowing.value = !!el && el.scrollHeight > el.clientHeight + 2;
}
watch(bodyHtml, () => {
  expanded.value = false;
  void measureOverflow();
});

const { enter: handleMouseEnter, leave: handleMouseLeave } = useArticleHoverRead(
  () => props.article,
  (id) => emit('hoverMarkAsRead', id),
  () => props.disabled === true || props.selectionMode === true
);

function handleBodyClick(event: MouseEvent) {
  const link = (event.target as Element | null)?.closest('a[href]');
  if (!link) return;
  // Links in a post open outside the app; the post itself does not open.
  event.preventDefault();
  event.stopPropagation();
  const href = link.getAttribute('href') || '';
  if (/^https?:\/\//i.test(href)) void openInBrowser(href);
}

function handleCardClick(event: MouseEvent) {
  // Selecting text in a post must not open it.
  if (!props.selectionMode && window.getSelection()?.toString()) return;
  emit('click', event);
}

function openImage(index: number) {
  emit('openImages', imageUrls.value, index);
}

onMounted(() => {
  void isMediaCacheEnabled().then((enabled) => (mediaCacheEnabled.value = enabled));
  void measureOverflow();
});
</script>

<template>
  <article
    :ref="(el) => emit('observeElement', el as Element | null)"
    :data-article-id="article.id"
    class="social-post"
    :class="{
      'is-read': article.is_read,
      'is-active': isActive,
      'is-selected': selected,
    }"
    :aria-label="authorName"
    @click="handleCardClick"
    @contextmenu="emit('contextmenu', $event)"
    @mouseenter="handleMouseEnter"
    @mouseleave="handleMouseLeave"
  >
    <span v-if="selectionMode" class="social-post__select" aria-hidden="true">
      <PhCheckSquare v-if="selected" :size="19" weight="fill" />
      <PhSquare v-else :size="19" />
    </span>

    <div class="social-post__avatar" aria-hidden="true">
      <FeedIcon v-if="feed" :feed="feed" class="size-full" />
    </div>

    <div class="min-w-0 flex-1">
      <header class="social-post__header">
        <span class="social-post__author">{{ authorName }}</span>
        <span v-if="showFeedTitle" class="social-post__feed">{{ feedTitle }}</span>
        <span class="social-post__dot" aria-hidden="true">·</span>
        <time
          class="social-post__time"
          :datetime="article.published_at"
          :title="formatArticleDateTime(article.published_at)"
        >
          {{ formatArticleDate(article.published_at) }}
        </time>
        <span
          v-if="!article.is_read"
          class="social-post__unread"
          :title="t('article.action.markAsRead')"
        ></span>
      </header>

      <div
        v-if="bodyHtml"
        ref="bodyRef"
        class="social-post__body"
        :class="{ 'is-clamped': !expanded, 'is-faded': overflowing && !expanded }"
        @click="handleBodyClick"
        v-html="bodyHtml"
      ></div>
      <button
        v-if="overflowing || expanded"
        type="button"
        class="social-post__more"
        :aria-expanded="expanded"
        @click.stop="expanded = !expanded"
      >
        {{ expanded ? t('article.social.showLess') : t('article.social.showMore') }}
      </button>

      <div v-if="grid.shown" class="social-post__images" :data-layout="grid.layout" @click.stop>
        <div
          v-for="(url, index) in imageUrls.slice(0, grid.shown)"
          :key="url"
          class="social-post__image"
        >
          <div v-if="failed.has(url)" class="social-post__image-failed" role="status">
            <PhImageBroken :size="22" aria-hidden="true" />
            <span>{{ t('article.social.imageFailed') }}</span>
            <button type="button" @click="retryImage(url)">
              {{ t('article.social.retryImage') }}
            </button>
          </div>
          <button
            v-else
            type="button"
            class="social-post__image-button"
            :aria-label="
              t('article.social.imageLabel', { index: index + 1, total: imageUrls.length })
            "
            @click="openImage(index)"
          >
            <img
              :src="imageSrc(url)"
              alt=""
              loading="lazy"
              decoding="async"
              referrerpolicy="no-referrer"
              @error="onImageError(url)"
            />
            <span
              v-if="index === grid.shown - 1 && hiddenImages > 0"
              class="social-post__image-more"
              :aria-label="t('article.social.moreImages', { count: hiddenImages })"
            >
              +{{ hiddenImages }}
            </span>
          </button>
        </div>
      </div>

      <footer class="social-post__actions" :aria-label="t('article.social.actions')" @click.stop>
        <button
          type="button"
          :title="t('article.social.openPost')"
          :aria-label="t('article.social.openPost')"
          @click="emit('click', $event)"
        >
          <PhArrowsOut :size="17" />
        </button>
        <button
          type="button"
          :aria-pressed="article.is_favorite"
          :title="
            article.is_favorite
              ? t('article.action.removeFromFavorites')
              : t('article.action.addToFavorite')
          "
          :aria-label="
            article.is_favorite
              ? t('article.action.removeFromFavorites')
              : t('article.action.addToFavorite')
          "
          :class="{ 'is-favorite': article.is_favorite }"
          @click="emit('action', 'toggleFavorite')"
        >
          <PhStar :size="17" :weight="article.is_favorite ? 'fill' : 'regular'" />
        </button>
        <button
          type="button"
          :aria-pressed="article.is_read_later"
          :title="
            article.is_read_later
              ? t('article.action.removeFromReadLater')
              : t('article.action.addToReadLater')
          "
          :aria-label="
            article.is_read_later
              ? t('article.action.removeFromReadLater')
              : t('article.action.addToReadLater')
          "
          :class="{ 'is-on': article.is_read_later }"
          @click="emit('action', 'toggleReadLater')"
        >
          <PhClockCountdown :size="17" :weight="article.is_read_later ? 'fill' : 'regular'" />
        </button>
        <button
          type="button"
          :title="
            article.is_read ? t('article.action.markAsUnread') : t('article.action.markAsRead')
          "
          :aria-label="
            article.is_read ? t('article.action.markAsUnread') : t('article.action.markAsRead')
          "
          @click="emit('action', 'toggleRead')"
        >
          <PhCircle :size="17" :weight="article.is_read ? 'regular' : 'fill'" />
        </button>
        <button
          type="button"
          :title="t('common.contextMenu.copyLink')"
          :aria-label="t('common.contextMenu.copyLink')"
          @click="emit('action', 'copyLink')"
        >
          <PhLinkSimple :size="17" />
        </button>
        <button
          type="button"
          :title="t('article.action.openInBrowser')"
          :aria-label="t('article.action.openInBrowser')"
          @click="emit('action', 'openBrowser')"
        >
          <PhArrowSquareOut :size="17" />
        </button>
      </footer>
    </div>
  </article>
</template>

<style scoped>
@reference "../../style.css";

.social-post {
  position: relative;
  display: flex;
  gap: 0.75rem;
  padding: 1rem 1.25rem 0.5rem;
  border-bottom: 1px solid var(--line-subtle);
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-standard);
}

.social-post:hover {
  background-color: var(--surface-hover);
}

.social-post.is-active,
.social-post.is-selected {
  background-color: var(--surface-selected);
}

.social-post__select {
  display: flex;
  align-items: flex-start;
  padding-top: 0.6rem;
  color: var(--accent-color);
}

.social-post__avatar {
  width: 2.5rem;
  height: 2.5rem;
  flex-shrink: 0;
  overflow: hidden;
  border-radius: 9999px;
  background-color: var(--surface-sunken);
}

.social-post__avatar :deep(img) {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.social-post__header {
  display: flex;
  min-width: 0;
  align-items: baseline;
  gap: 0.375rem;
  font-size: 0.875rem;
  line-height: 1.3;
}

.social-post__author {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-weight: 600;
  color: var(--text-primary);
}

.social-post__feed {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--text-secondary);
}

.social-post__dot,
.social-post__time {
  flex-shrink: 0;
  color: var(--text-tertiary);
  font-variant-numeric: tabular-nums;
}

.social-post__unread {
  width: 0.4rem;
  height: 0.4rem;
  flex-shrink: 0;
  align-self: center;
  border-radius: 9999px;
  background-color: var(--accent-color);
}

.social-post__body {
  margin-top: 0.25rem;
  user-select: text;
  -webkit-user-select: text;
  overflow-wrap: anywhere;
  font-size: 0.9375rem;
  line-height: 1.55;
  color: var(--text-primary);
}

.social-post__body.is-clamped {
  max-height: calc(1.55em * 12);
  overflow: hidden;
}

.social-post__body.is-faded {
  mask-image: linear-gradient(to bottom, #000 80%, transparent);
}

.social-post__body :deep(p) {
  margin: 0;
}

.social-post__body :deep(p + p) {
  margin-top: 0.5em;
}

.social-post__body :deep(*) {
  user-select: text;
  -webkit-user-select: text;
}

.social-post__body :deep(a) {
  color: var(--accent-color);
  cursor: pointer;
}

.social-post__body :deep(a:hover) {
  text-decoration: underline;
}

.social-post__body :deep(img) {
  display: inline;
  height: 1.2em;
  vertical-align: -0.2em;
}

.social-post__body :deep(:is(video, iframe)) {
  display: block;
  width: 100%;
  max-height: 24rem;
  margin-top: 0.5rem;
  border-radius: var(--radius-lg);
}

.social-post__body :deep(blockquote) {
  margin: 0.5em 0 0;
  padding: 0.5em 0.75em;
  border: 1px solid var(--line-strong);
  border-radius: var(--radius-lg);
  color: var(--text-secondary);
}

.social-post__more {
  margin-top: 0.25rem;
  font-size: 0.875rem;
  font-weight: 500;
  color: var(--accent-color);
}

.social-post__images {
  display: grid;
  gap: 0.25rem;
  margin-top: 0.625rem;
  overflow: hidden;
  border-radius: var(--radius-lg);
}

.social-post__images[data-layout='single'] {
  grid-template-columns: 1fr;
}

.social-post__images[data-layout='two'],
.social-post__images[data-layout='four'] {
  grid-template-columns: repeat(2, 1fr);
}

.social-post__images[data-layout='three'] {
  grid-template-columns: 2fr 1fr;
  grid-template-rows: repeat(2, 1fr);
}

.social-post__images[data-layout='three'] .social-post__image:first-child {
  grid-row: span 2;
}

.social-post__images[data-layout='nine'] {
  grid-template-columns: repeat(3, 1fr);
}

.social-post__image {
  position: relative;
  aspect-ratio: 1;
  min-height: 0;
  overflow: hidden;
  background-color: var(--surface-sunken);
}

.social-post__images[data-layout='single'] .social-post__image {
  aspect-ratio: auto;
  max-height: 32rem;
}

.social-post__images[data-layout='two'] .social-post__image {
  aspect-ratio: 4 / 5;
}

.social-post__images[data-layout='three'] .social-post__image {
  aspect-ratio: auto;
}

.social-post__images[data-layout='three'] {
  aspect-ratio: 3 / 2;
}

.social-post__image-button {
  display: block;
  width: 100%;
  height: 100%;
  cursor: zoom-in;
}

.social-post__image-button img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  pointer-events: none;
}

.social-post__images[data-layout='single'] .social-post__image-button img {
  max-height: 32rem;
  object-fit: contain;
  background-color: var(--surface-sunken);
}

.social-post__image-more {
  position: absolute;
  inset: 0;
  display: grid;
  place-items: center;
  background: rgb(0 0 0 / 45%);
  font-size: 1.5rem;
  font-weight: 600;
  color: #fff;
}

.social-post__image-failed {
  display: flex;
  height: 100%;
  min-height: 6rem;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 0.25rem;
  padding: 0.5rem;
  font-size: 0.75rem;
  text-align: center;
  color: var(--text-tertiary);
}

.social-post__image-failed button {
  padding: 0.15rem 0.5rem;
  border-radius: var(--radius-sm);
  color: var(--accent-color);
}

.social-post__image-failed button:hover {
  background-color: var(--surface-hover);
}

.social-post__actions {
  display: flex;
  gap: 0.125rem;
  margin: 0.375rem 0 0 -0.5rem;
}

.social-post__actions button {
  display: grid;
  width: 2rem;
  height: 2rem;
  place-items: center;
  border-radius: 9999px;
  color: var(--text-tertiary);
  transition:
    background-color var(--duration-fast) var(--ease-standard),
    color var(--duration-fast) var(--ease-standard);
}

.social-post__actions button:hover {
  background-color: var(--surface-active);
  color: var(--text-primary);
}

.social-post__actions button.is-favorite {
  color: #eab308;
}

.social-post__actions button.is-on {
  color: var(--accent-color);
}
</style>
