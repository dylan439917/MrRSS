<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import {
  PhArrowClockwise,
  PhArrowCounterClockwise,
  PhHeadphones,
  PhPause,
  PhPlay,
  PhSpinner,
  PhX,
} from '@phosphor-icons/vue';
import { usePlayerStore } from '@/stores/player';
import { formatMediaDuration } from '@/utils/mediaDuration';

const player = usePlayerStore();
const { t } = useI18n();

const episode = computed(() => player.episode);
const coverFailed = ref(false);
watch(
  () => episode.value?.coverUrl,
  () => (coverFailed.value = false)
);

const elapsed = computed(() => formatMediaDuration(player.currentTime) || '0:00');
const total = computed(() => formatMediaDuration(player.duration));

function openEpisode() {
  if (!episode.value) return;
  window.dispatchEvent(
    new CustomEvent('open-podcast-episode', { detail: { articleId: episode.value.articleId } })
  );
}

// Seek by clicking or dragging along the progress bar.
let barRect: DOMRect | null = null;
function seekFrom(event: PointerEvent) {
  if (!barRect || !player.duration) return;
  const ratio = Math.max(0, Math.min(1, (event.clientX - barRect.left) / barRect.width));
  player.seek(ratio * player.duration);
}
function onBarDown(event: PointerEvent) {
  const bar = event.currentTarget as HTMLElement;
  barRect = bar.getBoundingClientRect();
  bar.setPointerCapture?.(event.pointerId);
  seekFrom(event);
}
function onBarMove(event: PointerEvent) {
  if (barRect && event.buttons) seekFrom(event);
}
function onBarUp() {
  barRect = null;
}
function onBarKey(event: KeyboardEvent) {
  const step = event.key === 'ArrowLeft' ? -5 : event.key === 'ArrowRight' ? 5 : 0;
  if (!step) return;
  event.preventDefault();
  player.skip(step);
}
</script>

<template>
  <Transition
    enter-active-class="transition duration-200 ease-out"
    enter-from-class="translate-y-3 opacity-0"
    leave-active-class="transition duration-150 ease-in"
    leave-to-class="translate-y-3 opacity-0"
  >
    <section
      v-if="episode"
      class="mini-player"
      :aria-label="t('article.podcast.nowPlaying')"
      @keydown.space.stop
    >
      <button
        type="button"
        class="mini-player__cover"
        :title="t('article.podcast.openEpisode')"
        :aria-label="t('article.podcast.openEpisode')"
        @click="openEpisode"
      >
        <img
          v-if="episode.coverUrl && !coverFailed"
          :src="episode.coverUrl"
          alt=""
          decoding="async"
          @error="coverFailed = true"
        />
        <PhHeadphones v-else :size="20" aria-hidden="true" />
      </button>

      <div class="mini-player__info">
        <button
          type="button"
          class="mini-player__title"
          :title="episode.title"
          @click="openEpisode"
        >
          {{ episode.title }}
        </button>
        <p class="mini-player__show">
          <span v-if="episode.showTitle" class="truncate">{{ episode.showTitle }}</span>
          <span class="mini-player__time"
            >{{ elapsed }}<template v-if="total"> / {{ total }}</template></span
          >
        </p>
      </div>

      <div class="mini-player__controls">
        <button
          type="button"
          class="mini-player__skip"
          :title="t('article.podcast.skipBack')"
          :aria-label="t('article.podcast.skipBack')"
          @click="player.skip(-15)"
        >
          <PhArrowCounterClockwise :size="18" aria-hidden="true" />
          <span aria-hidden="true">15</span>
        </button>
        <button
          type="button"
          class="mini-player__play"
          :title="player.isPlaying ? t('article.podcast.pause') : t('article.podcast.resume')"
          :aria-label="player.isPlaying ? t('article.podcast.pause') : t('article.podcast.resume')"
          @click="player.toggle()"
        >
          <PhSpinner v-if="player.isLoading" :size="18" class="animate-spin" aria-hidden="true" />
          <PhPause v-else-if="player.isPlaying" :size="18" weight="fill" aria-hidden="true" />
          <PhPlay v-else :size="18" weight="fill" class="ms-0.5" aria-hidden="true" />
        </button>
        <button
          type="button"
          class="mini-player__skip"
          :title="t('article.podcast.skipForward')"
          :aria-label="t('article.podcast.skipForward')"
          @click="player.skip(30)"
        >
          <PhArrowClockwise :size="18" aria-hidden="true" />
          <span aria-hidden="true">30</span>
        </button>
        <button
          type="button"
          class="mini-player__rate"
          :title="t('article.podcast.speed')"
          :aria-label="`${t('article.podcast.speed')}: ${player.rate}×`"
          @click="player.cycleRate()"
        >
          {{ player.rate }}×
        </button>
        <button
          type="button"
          class="mini-player__close"
          :title="t('article.podcast.closePlayer')"
          :aria-label="t('article.podcast.closePlayer')"
          @click="player.stop()"
        >
          <PhX :size="16" aria-hidden="true" />
        </button>
      </div>

      <div
        class="mini-player__bar"
        role="slider"
        tabindex="0"
        :aria-label="t('article.audioPlayer.seek')"
        :aria-valuemin="0"
        :aria-valuemax="Math.round(player.duration)"
        :aria-valuenow="Math.round(player.currentTime)"
        :aria-valuetext="total ? `${elapsed} / ${total}` : elapsed"
        @pointerdown="onBarDown"
        @pointermove="onBarMove"
        @pointerup="onBarUp"
        @pointercancel="onBarUp"
        @keydown="onBarKey"
      >
        <span
          class="mini-player__buffered"
          :style="{ width: `${Math.min(player.buffered, 100)}%` }"
        ></span>
        <span class="mini-player__played" :style="{ width: `${player.progressPercent}%` }"></span>
      </div>
      <p v-if="player.error" class="sr-only" role="alert">
        {{ t('article.audioPlayer.audioPlaybackError') }}
      </p>
    </section>
  </Transition>
</template>

<style scoped>
@reference "../../style.css";

.mini-player {
  position: fixed;
  left: 50%;
  bottom: 1rem;
  z-index: 45;
  display: grid;
  width: min(34rem, calc(100vw - 2rem));
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-items: center;
  gap: 0.75rem;
  padding: 0.625rem 0.75rem 0.875rem;
  overflow: hidden;
  border: 1px solid var(--glass-border);
  border-radius: var(--radius-xl);
  background-color: color-mix(in srgb, var(--surface-raised) 92%, transparent);
  box-shadow: var(--shadow-lg);
  transform: translateX(-50%);
  -webkit-backdrop-filter: var(--glass-blur);
  backdrop-filter: var(--glass-blur);
}

.mini-player__cover {
  display: grid;
  width: 2.75rem;
  height: 2.75rem;
  place-items: center;
  overflow: hidden;
  border-radius: var(--radius-md);
  background-color: var(--surface-selected);
  color: var(--accent-color);
}

.mini-player__cover img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.mini-player__info {
  min-width: 0;
}

.mini-player__title {
  display: block;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 0.875rem;
  font-weight: 600;
  color: var(--text-primary);
}

.mini-player__title:hover {
  color: var(--accent-color);
}

.mini-player__show {
  display: flex;
  min-width: 0;
  gap: 0.5rem;
  margin: 0.125rem 0 0;
  font-size: 0.75rem;
  color: var(--text-secondary);
}

.mini-player__time {
  flex-shrink: 0;
  font-variant-numeric: tabular-nums;
  color: var(--text-tertiary);
}

.mini-player__controls {
  display: flex;
  align-items: center;
  gap: 0.125rem;
}

.mini-player__skip,
.mini-player__close {
  position: relative;
  display: grid;
  width: 2rem;
  height: 2rem;
  place-items: center;
  border-radius: 9999px;
  color: var(--text-secondary);
}

.mini-player__skip span {
  position: absolute;
  inset: 0;
  display: grid;
  place-items: center;
  padding-top: 0.1rem;
  font-size: 0.5rem;
  font-weight: 700;
}

.mini-player__play {
  display: grid;
  width: 2.25rem;
  height: 2.25rem;
  place-items: center;
  border-radius: 9999px;
  background-color: var(--accent-fill, var(--accent-color));
  color: var(--text-on-accent);
}

.mini-player__rate {
  min-width: 2.5rem;
  height: 1.75rem;
  padding: 0 0.375rem;
  border-radius: var(--radius-sm);
  font-size: 0.75rem;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  color: var(--text-secondary);
}

.mini-player__skip:hover,
.mini-player__close:hover,
.mini-player__rate:hover {
  background-color: var(--surface-hover);
  color: var(--text-primary);
}

.mini-player__bar {
  position: absolute;
  left: 0;
  right: 0;
  bottom: 0;
  height: 0.375rem;
  cursor: pointer;
  background-color: var(--surface-active);
  touch-action: none;
}

.mini-player__buffered,
.mini-player__played {
  position: absolute;
  top: 0;
  bottom: 0;
  left: 0;
}

.mini-player__buffered {
  background-color: color-mix(in srgb, var(--text-primary) 12%, transparent);
}

.mini-player__played {
  background-color: var(--accent-color);
}

@media (max-width: 520px) {
  .mini-player__skip,
  .mini-player__rate {
    display: none;
  }
}
</style>
