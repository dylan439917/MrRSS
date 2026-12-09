<script lang="ts">
// One `online` listener serves every icon: the sidebar can hold thousands.
const retryOnOnline = new Set<() => void>();
function notifyOnline() {
  retryOnOnline.forEach((retry) => retry());
}

// Favicon address for a site address; parsing a URL per row is a noticeable
// share of mounting a sidebar with a thousand feeds.
const faviconCache = new Map<string, string>();
function faviconFor(candidate: string): string {
  let favicon = faviconCache.get(candidate);
  if (favicon === undefined) {
    favicon = '';
    try {
      const url = new URL(candidate);
      if (['http:', 'https:'].includes(url.protocol))
        favicon = `https://www.google.com/s2/favicons?domain=${encodeURIComponent(url.hostname)}`;
    } catch {
      // Not a URL: the caller tries the next candidate.
    }
    if (faviconCache.size > 5000) faviconCache.clear();
    faviconCache.set(candidate, favicon);
  }
  return favicon;
}
</script>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue';
import { PhRss } from '@phosphor-icons/vue';
import type { Feed } from '@/types/models';

const props = defineProps<{ feed: Feed; lazy?: boolean }>();
const attempt = ref(0);
const generation = ref(0);
const image = ref<HTMLImageElement | null>(null);

const sources = computed(() => {
  let favicon = '';
  // Use the parsed website link for hosted feeds such as RSSHub.
  for (const candidate of [props.feed.link, props.feed.website_url, props.feed.url]) {
    if (!candidate) continue;
    favicon = faviconFor(candidate);
    if (favicon) break;
  }
  return [...new Set([props.feed.image_url, favicon].filter((url): url is string => !!url))];
});
const source = computed(() => sources.value[attempt.value] || '');
const imageKey = computed(() => `${generation.value}:${attempt.value}`);

function reset() {
  attempt.value = 0;
  generation.value++;
}

function retryFailed() {
  if (attempt.value > 0) reset();
}

function handleError(event: Event) {
  // An error from a replaced image must not discard its replacement.
  if (event.target !== image.value || image.value?.dataset.attempt !== imageKey.value) return;
  attempt.value++;
}

watch([() => props.feed.id, () => JSON.stringify(sources.value)], reset);
watch(() => props.feed.last_updated || props.feed.last_fetched_at, retryFailed);
onMounted(() => {
  if (retryOnOnline.size === 0) window.addEventListener('online', notifyOnline);
  retryOnOnline.add(retryFailed);
});
onUnmounted(() => {
  retryOnOnline.delete(retryFailed);
  if (retryOnOnline.size === 0) window.removeEventListener('online', notifyOnline);
});
</script>

<template>
  <span class="inline-flex items-center justify-center shrink-0" aria-hidden="true">
    <img
      v-if="source"
      :key="imageKey"
      ref="image"
      :data-attempt="imageKey"
      :src="source"
      alt=""
      class="w-full h-full object-contain"
      :loading="lazy ? 'lazy' : undefined"
      @error="handleError"
    />
    <PhRss v-else class="w-4/5 h-4/5 text-text-tertiary" data-testid="feed-icon-fallback" />
  </span>
</template>
