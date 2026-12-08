<script setup lang="ts">
import { computed } from 'vue';
import { PhSpinnerGap, PhTranslate, PhArrowsClockwise, PhRss } from '@phosphor-icons/vue';
import FeedIcon from '@/components/common/FeedIcon.vue';
import type { Article } from '@/types/models';
import { useArticleDateFormat } from '@/composables/article/useArticleDateFormat';
import { useI18n } from 'vue-i18n';
import { useAppStore } from '@/stores/app';

interface Props {
  article: Article;
  translatedTitle: string;
  isTranslatingTitle: boolean;
  translationEnabled: boolean;
  translateTitleEnabled?: boolean;
  translationOnlyMode?: boolean;
  manualTranslation?: boolean;
  translationSkipped?: boolean;
  isTranslatingContent?: boolean;
  /** Estimated reading time in minutes; hidden when 0. */
  readingMinutes?: number;
}

const props = withDefaults(defineProps<Props>(), {
  manualTranslation: false,
  translateTitleEnabled: true,
  translationOnlyMode: false,
  translationSkipped: false,
  isTranslatingContent: false,
  readingMinutes: 0,
});

const emit = defineEmits<{
  'force-translate': [];
  'translate-title': [];
}>();

const { t } = useI18n();
const store = useAppStore();
const feed = computed(() => store.feedMap.get(props.article.feed_id));
const feedTitle = computed(() => props.article.feed_title || feed.value?.title);

const { formatArticleDate: formatDateWithI18n, formatArticleDateTime } = useArticleDateFormat();

// Computed: check if we should show bilingual title
const showBilingualTitle = computed(() => {
  return (
    props.translationEnabled &&
    props.translatedTitle &&
    props.translatedTitle !== props.article?.title
  );
});

// Computed: translation status text
const translationStatusText = computed(() => {
  if (props.translationSkipped) {
    return t('setting.content.translationSkippedAlreadyTarget');
  }
  return props.manualTranslation
    ? t('article.translation.manualMode')
    : t('common.toast.autoTranslateEnabled');
});

function selectArticleFeed() {
  store.selectFeedInArticleList(props.article.feed_id, props.article.id);
}
</script>

<template>
  <header class="article-header" @keydown.enter.stop @keydown.space.stop>
    <h1
      class="article-headline font-bold tracking-tight text-balance break-words text-text-primary select-text"
    >
      {{ translationOnlyMode && showBilingualTitle ? translatedTitle : article.title }}
    </h1>
    <p
      v-if="showBilingualTitle && !translationOnlyMode"
      class="mt-2.5 border-s-2 border-line-strong ps-2.5 text-base leading-snug break-words text-text-secondary select-text @lg:text-lg"
    >
      {{ translatedTitle }}
    </p>

    <div class="article-meta">
      <button
        type="button"
        class="article-meta__feed"
        :title="t('article.action.goToFeed')"
        :aria-label="feedTitle ? undefined : t('article.action.goToFeed')"
        @click="selectArticleFeed"
      >
        <FeedIcon v-if="feed" :feed="feed" class="size-4 shrink-0" />
        <PhRss v-else :size="16" class="shrink-0 text-text-tertiary" aria-hidden="true" />
        <span class="min-w-0 truncate">{{ feedTitle }}</span>
      </button>
      <span v-if="article.author && article.author !== feedTitle" class="article-meta__item">
        {{ article.author }}
      </span>
      <time
        class="article-meta__item tabular-nums"
        :datetime="article.published_at"
        :title="formatArticleDateTime(article.published_at)"
      >
        {{ formatDateWithI18n(article.published_at) }}
      </time>
      <span v-if="readingMinutes > 0" class="article-meta__item">
        {{ t('article.content.readingTime', { minutes: readingMinutes }, readingMinutes) }}
      </span>
    </div>

    <div
      v-if="translationEnabled"
      class="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-text-secondary"
    >
      <span
        class="inline-flex items-center gap-1"
        :class="{ 'text-amber-600 dark:text-amber-400': translationSkipped }"
      >
        {{ translationStatusText }}
        <button
          v-if="translationSkipped"
          type="button"
          class="grid size-5 shrink-0 place-items-center rounded transition-colors hover:bg-surface-hover disabled:opacity-50"
          :disabled="isTranslatingContent"
          :title="t('common.text.forceTranslate')"
          :aria-label="t('common.text.forceTranslate')"
          @click="emit('force-translate')"
        >
          <PhSpinnerGap v-if="isTranslatingContent" :size="12" class="animate-spin" />
          <PhArrowsClockwise v-else :size="12" />
        </button>
      </span>
      <button
        v-if="translateTitleEnabled"
        type="button"
        class="inline-flex min-h-6 items-center gap-1 text-accent hover:underline disabled:opacity-50"
        :disabled="isTranslatingTitle"
        :aria-busy="isTranslatingTitle"
        @click="emit('translate-title')"
      >
        <PhSpinnerGap v-if="isTranslatingTitle" :size="14" class="animate-spin" />
        <PhTranslate v-else :size="14" />
        {{
          t(
            isTranslatingTitle
              ? 'article.translation.translatingTitle'
              : 'article.translation.translateTitle'
          )
        }}
      </button>
    </div>
  </header>
</template>

<style scoped>
.article-header {
  margin-bottom: 2rem;
}

.article-headline {
  font-size: clamp(1.5rem, 1rem + 2.6cqi, 2.125rem);
  line-height: 1.2;
}

.article-meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.25rem 0;
  margin-top: 0.875rem;
  font-size: 0.8125rem;
  color: var(--text-secondary);
}

.article-meta__feed {
  display: inline-flex;
  min-width: 0;
  max-width: 100%;
  align-items: center;
  gap: 0.4rem;
  margin-inline-start: -0.375rem;
  padding: 0.2rem 0.375rem;
  border-radius: var(--radius-sm);
  font-weight: 500;
  color: var(--text-primary);
  transition:
    background-color var(--duration-fast) var(--ease-standard),
    color var(--duration-fast) var(--ease-standard);
}

.article-meta__feed:hover {
  background-color: var(--surface-hover);
  color: var(--accent-color);
}

/* A middle dot separates the items that follow the feed. */
.article-meta__item::before {
  content: '·';
  margin-inline: 0.45rem;
  color: var(--text-tertiary);
}

/* The feed button's own padding already spaces the first dot. */
.article-meta__feed + .article-meta__item::before {
  margin-inline-start: 0.1rem;
}
</style>
