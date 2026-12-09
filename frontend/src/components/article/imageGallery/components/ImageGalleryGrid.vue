<script setup lang="ts">
import { useI18n } from 'vue-i18n';
import {
  computed,
  onBeforeUnmount,
  ref,
  shallowRef,
  watch,
  type ComponentPublicInstance,
} from 'vue';
import { PhCheckCircle, PhImage } from '@phosphor-icons/vue';
import type { Article } from '@/types/models';
import ImageCard from './ImageCard.vue';
import { CARD_GAP, columnOffsets, columnWindow } from '../composables/masonryWindow';

interface Props {
  columns: Article[][];
  imageDimensions: Map<number, { width: number; height: number }>;
  isLoading: boolean;
  showOnlyUnread: boolean;
  showTextOverlay: boolean;
  imageCountCache: Map<number, number>;
  showMarkAllRead: boolean;
}

const props = defineProps<Props>();

const emit = defineEmits<{
  imageSize: [id: number, width: number, height: number];
  openImage: [article: Article];
  contextMenu: [event: MouseEvent, article: Article];
  toggleFavorite: [article: Article, event: Event];
  containerMounted: [element: HTMLElement];
  markAllRead: [];
}>();

const { t } = useI18n();
const hasImages = computed(() => props.columns.some((column) => column.length > 0));

// Local ref for the container element
const localContainerRef = ref<HTMLElement | null>(null);

// Emit event when container is mounted so parent can set up its ref
watch(
  localContainerRef,
  (newVal) => {
    if (newVal) {
      emit('containerMounted', newVal);
    }
  },
  { immediate: true }
);

interface CardHandlers {
  article: Article;
  /** Template ref: measures the card while it is rendered. */
  element: (el: Element | ComponentPublicInstance | null) => void;
  imageSize: (width: number, height: number) => void;
  open: () => void;
  contextMenu: (event: MouseEvent) => void;
  favorite: (event: Event) => void;
}
// Handlers are kept per article so a card's props stay the same between
// renders. New functions on every render made each page of results
// re-render every card already shown (seconds of work at a few thousand).
const cardHandlers = new Map<number, CardHandlers>();
function handlersFor(article: Article): CardHandlers {
  let handlers = cardHandlers.get(article.id);
  if (!handlers) {
    const entry: CardHandlers = {
      article,
      imageSize: (width, height) => emit('imageSize', entry.article.id, width, height),
      open: () => emit('openImage', entry.article),
      contextMenu: (event) => emit('contextMenu', event, entry.article),
      favorite: (event) => emit('toggleFavorite', entry.article, event),
      element: (el) => observeCard(entry.article.id, el),
    };
    handlers = entry;
    cardHandlers.set(article.id, handlers);
  }
  // The list can replace an article with a fresh copy of it.
  handlers.article = article;
  return handlers;
}
watch(
  () => props.columns,
  (columns) => {
    const shown = new Set(columns.flat().map((article) => article.id));
    for (const id of cardHandlers.keys()) if (!shown.has(id)) cardHandlers.delete(id);
    if ([...measuredHeights.value.keys()].some((id) => !shown.has(id)))
      measuredHeights.value = new Map([...measuredHeights.value].filter(([id]) => shown.has(id)));
  }
);

// Virtual scrolling. Past VIRTUALIZE_AFTER cards only the cards near the
// viewport are rendered; spacers keep each column its full height. With all
// cards in the DOM, 4,000 images meant 150,000 nodes and 50-120 ms stalls
// on every page loaded.
const VIRTUALIZE_AFTER = 200;
// Cards rendered beyond the viewport, in viewport heights, above and below.
const OVERSCAN = 1.5;
// The grid's padding (p-4) above the first card.
const GRID_PADDING = 16;
// Estimated text area under an image, until the card is measured.
const CARD_TEXT_ESTIMATE = 80;

const scrollTop = ref(0);
const viewportHeight = ref(0);
const containerWidth = ref(0);
const measuredHeights = shallowRef(new Map<number, number>());
const cardCount = computed(() => props.columns.reduce((sum, column) => sum + column.length, 0));
const virtual = computed(() => cardCount.value > VIRTUALIZE_AFTER && viewportHeight.value > 0);

let frame: number | null = null;
function readViewport() {
  frame = null;
  const el = localContainerRef.value;
  if (!el) return;
  scrollTop.value = el.scrollTop;
  viewportHeight.value = el.clientHeight;
  containerWidth.value = el.clientWidth;
}
function scheduleViewportRead() {
  if (frame === null) frame = requestAnimationFrame(readViewport);
}

const pendingHeights = new Map<number, number>();
let heightFrame: number | null = null;
const cardObserver =
  typeof ResizeObserver === 'undefined'
    ? null
    : new ResizeObserver((entries) => {
        for (const entry of entries) {
          const id = Number((entry.target as HTMLElement).dataset.galleryArticle);
          const height = (entry.target as HTMLElement).offsetHeight;
          if (id && height > 0 && measuredHeights.value.get(id) !== height)
            pendingHeights.set(id, height);
        }
        if (pendingHeights.size && heightFrame === null)
          heightFrame = requestAnimationFrame(() => {
            heightFrame = null;
            const next = new Map(measuredHeights.value);
            pendingHeights.forEach((height, id) => next.set(id, height));
            pendingHeights.clear();
            measuredHeights.value = next;
          });
      });
const observed = new Map<number, Element>();
function observeCard(id: number, el: Element | ComponentPublicInstance | null) {
  const element = el && '$el' in el ? (el.$el as Element) : (el as Element | null);
  const previous = observed.get(id);
  if (previous === element) return;
  if (previous) cardObserver?.unobserve(previous);
  if (element instanceof Element) {
    observed.set(id, element);
    cardObserver?.observe(element);
  } else observed.delete(id);
}

function cardHeight(article: Article, width: number): number {
  const measured = measuredHeights.value.get(article.id);
  if (measured) return measured;
  const size = props.imageDimensions.get(article.id);
  return width * (size ? size.height / size.width : 0.75) + CARD_TEXT_ESTIMATE;
}

const columnWindows = computed(() => {
  if (!virtual.value) return null;
  const count = Math.max(1, props.columns.length);
  const width = Math.max(
    1,
    (containerWidth.value - 2 * GRID_PADDING - (count - 1) * CARD_GAP) / count
  );
  const overscan = viewportHeight.value * OVERSCAN;
  const top = scrollTop.value - GRID_PADDING - overscan;
  const bottom = scrollTop.value - GRID_PADDING + viewportHeight.value + overscan;
  return props.columns.map((column) =>
    columnWindow(columnOffsets(column.map((article) => cardHeight(article, width))), top, bottom)
  );
});

/** The cards of a column to render: all of them, or those near the viewport. */
function visibleCards(column: Article[], index: number): Article[] {
  const window = columnWindows.value?.[index];
  return window ? column.slice(window.start, window.end) : column;
}

let containerObserver: ResizeObserver | null = null;
watch(
  localContainerRef,
  (el, _, onCleanup) => {
    if (!el) return;
    el.addEventListener('scroll', scheduleViewportRead, { passive: true });
    if (typeof ResizeObserver !== 'undefined') {
      containerObserver = new ResizeObserver(scheduleViewportRead);
      containerObserver.observe(el);
    }
    readViewport();
    onCleanup(() => {
      el.removeEventListener('scroll', scheduleViewportRead);
      containerObserver?.disconnect();
      containerObserver = null;
    });
  },
  { immediate: true }
);
onBeforeUnmount(() => {
  if (frame !== null) cancelAnimationFrame(frame);
  if (heightFrame !== null) cancelAnimationFrame(heightFrame);
  cardObserver?.disconnect();
});

/**
 * Get image count for an article
 */
function getImageCount(article: Article): number {
  return props.imageCountCache.get(article.id) || 1;
}
</script>

<template>
  <div
    ref="localContainerRef"
    class="flex-1 min-h-0 min-w-0 overflow-y-auto"
    data-testid="gallery-scroll"
  >
    <!-- Masonry Grid -->
    <div v-if="hasImages" class="p-4 flex gap-4">
      <div
        v-for="(column, colIndex) in columns"
        :key="colIndex"
        class="flex-1 min-w-0 flex flex-col gap-4"
      >
        <div
          v-if="columnWindows?.[colIndex]?.before"
          :style="{ height: `${columnWindows[colIndex].before}px` }"
          aria-hidden="true"
        />
        <ImageCard
          v-for="article in visibleCards(column, colIndex)"
          :key="article.id"
          :ref="handlersFor(article).element"
          :article="article"
          :image-size="imageDimensions.get(article.id)"
          :image-count="getImageCount(article)"
          :show-text-overlay="showTextOverlay"
          @image-size="handlersFor(article).imageSize"
          @click="handlersFor(article).open"
          @context-menu="handlersFor(article).contextMenu"
          @favorite="handlersFor(article).favorite"
        />
        <div
          v-if="columnWindows?.[colIndex]?.after"
          :style="{ height: `${columnWindows[colIndex].after}px` }"
          aria-hidden="true"
        />
      </div>
    </div>

    <div v-if="showMarkAllRead" class="px-4 pb-6 text-center">
      <button
        type="button"
        class="inline-flex cursor-pointer items-center gap-2 rounded-lg bg-accent px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-accent-hover"
        @click="emit('markAllRead')"
      >
        <PhCheckCircle :size="18" />
        {{ t('article.imageGallery.markAllRead') }}
      </button>
    </div>

    <!-- Empty State -->
    <div
      v-if="!hasImages && !isLoading"
      class="flex min-h-full w-full flex-col items-center justify-center p-6 text-center text-text-secondary"
      data-testid="gallery-empty"
    >
      <template v-if="showOnlyUnread">
        <PhCheckCircle :size="40" weight="duotone" class="mb-3 text-green-500" aria-hidden="true" />
        <div class="text-base font-medium text-text-primary">
          {{ t('article.list.allCaughtUp') }}
        </div>
        <div class="mt-1 text-sm">{{ t('article.list.noUnreadArticles') }}</div>
      </template>
      <template v-else>
        <PhImage :size="64" class="mb-4 opacity-50" aria-hidden="true" />
        <p class="text-sm font-medium">{{ t('article.content.noArticles') }}</p>
      </template>
    </div>

    <!-- Loading Indicator -->
    <div v-if="isLoading" class="flex justify-center py-8">
      <div
        class="w-8 h-8 border-4 border-accent border-t-transparent rounded-full animate-spin"
      ></div>
    </div>
  </div>
</template>

<style scoped>
/* Define keyframes for spinner animation */
@keyframes spin {
  from {
    transform: rotate(0deg);
  }
  to {
    transform: rotate(360deg);
  }
}
</style>
