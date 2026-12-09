<script setup lang="ts">
import { useI18n } from 'vue-i18n';

/** Placeholder rows shaped like the layout that is loading. */
withDefaults(defineProps<{ layout?: 'list' | 'social' | 'videos' | 'audio'; count?: number }>(), {
  layout: 'list',
  count: 6,
});
const { t } = useI18n();
</script>

<template>
  <div
    class="skeleton"
    :class="`skeleton--${layout}`"
    role="status"
    :aria-label="t('article.list.loadingArticles')"
    data-testid="list-skeleton"
  >
    <div v-for="n in count" :key="n" class="skeleton__item" aria-hidden="true">
      <span v-if="layout === 'videos'" class="skeleton__block skeleton__media"></span>
      <span
        v-else-if="layout !== 'list' || n % 2"
        class="skeleton__block skeleton__thumb"
        :class="{ 'skeleton__thumb--round': layout === 'social' }"
      ></span>
      <span class="skeleton__lines">
        <span class="skeleton__block skeleton__line skeleton__line--title"></span>
        <span class="skeleton__block skeleton__line"></span>
        <span class="skeleton__block skeleton__line skeleton__line--short"></span>
      </span>
    </div>
  </div>
</template>

<style scoped>
.skeleton--list .skeleton__item,
.skeleton--social .skeleton__item,
.skeleton--audio .skeleton__item {
  display: flex;
  gap: 0.75rem;
  padding: 1rem 1.25rem;
  border-bottom: 1px solid var(--line-subtle);
}

.skeleton--social,
.skeleton--audio {
  max-width: 44rem;
  margin-inline: auto;
}

.skeleton--videos {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 17rem), 1fr));
  gap: 1rem 0.75rem;
  padding: 1rem;
}

.skeleton--videos .skeleton__item {
  display: flex;
  flex-direction: column;
  gap: 0.625rem;
}

.skeleton__block {
  display: block;
  border-radius: var(--radius-sm);
  background: linear-gradient(
    90deg,
    var(--surface-hover) 25%,
    var(--surface-active) 50%,
    var(--surface-hover) 75%
  );
  background-size: 200% 100%;
  animation: skeleton-shimmer 1.4s ease-in-out infinite;
}

.skeleton__thumb {
  width: 6.5rem;
  height: 4.5rem;
  flex-shrink: 0;
  border-radius: var(--radius-md);
}

.skeleton--audio .skeleton__thumb {
  width: 4.5rem;
}

.skeleton__thumb--round {
  width: 2.5rem;
  height: 2.5rem;
  border-radius: 9999px;
}

.skeleton__media {
  aspect-ratio: 16 / 9;
  border-radius: var(--radius-lg);
}

.skeleton__lines {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 0.5rem;
  padding-top: 0.125rem;
}

.skeleton__line {
  height: 0.75rem;
}

.skeleton__line--title {
  width: 80%;
  height: 0.95rem;
}

.skeleton__line--short {
  width: 45%;
}

@keyframes skeleton-shimmer {
  from {
    background-position: 200% 0;
  }
  to {
    background-position: -200% 0;
  }
}

@media (prefers-reduced-motion: reduce) {
  .skeleton__block {
    animation: none;
  }
}
</style>
