<script setup lang="ts">
import { ref, computed, watch } from 'vue';
import {
  PhMusicNotes,
  PhSpeakerHigh,
  PhPlay,
  PhPause,
  PhSpinner,
  PhArrowCounterClockwise,
  PhArrowClockwise,
  PhDownloadSimple,
  PhHeadphones,
} from '@phosphor-icons/vue';
import { useI18n } from 'vue-i18n';
import { usePlayerStore, type PlayerEpisode } from '@/stores/player';

interface Props {
  audioUrl: string;
  articleTitle: string;
  coverUrl?: string;
  sourceTitle?: string;
  /** Article the audio belongs to; keys the saved listening progress. */
  articleId?: number;
  /** Length in seconds stated by the feed. */
  duration?: number;
}

const props = defineProps<Props>();

const { t } = useI18n();
const player = usePlayerStore();
const coverFailed = ref(false);
const sourceMark = computed(() => Array.from(props.sourceTitle?.trim() || '')[0]);
watch(
  () => props.coverUrl,
  () => {
    coverFailed.value = false;
  }
);

// This control drives the app-wide player; it shows live state only while its
// episode is the one loaded there, and saved progress otherwise.
const isCurrent = computed(() => player.isCurrent(props.audioUrl, props.articleId));
const saved = computed(() =>
  props.articleId !== undefined ? player.progressFor(props.articleId) : undefined
);
const isPlaying = computed(() => isCurrent.value && player.isPlaying);
const isLoading = computed(() => isCurrent.value && player.isLoading);
const duration = computed(() =>
  isCurrent.value && player.duration
    ? player.duration
    : props.duration || saved.value?.duration || 0
);
const currentTime = computed(() =>
  isCurrent.value ? player.currentTime : saved.value && !saved.value.done ? saved.value.position : 0
);
const buffered = computed(() => (isCurrent.value ? player.buffered : 0));
const playbackSpeed = computed(() => player.rate);
const volume = computed(() => player.volume);

function episode(): PlayerEpisode {
  return {
    articleId: props.articleId ?? -1,
    audioUrl: props.audioUrl,
    title: props.articleTitle,
    showTitle: props.sourceTitle,
    coverUrl: props.coverUrl,
    duration: props.duration,
  };
}

async function start(startAt?: number) {
  const ok = await player.play(episode(), startAt === undefined ? {} : { startAt });
  if (!ok) window.showToast(t('article.audioPlayer.audioPlaybackError'), 'error');
}

// Format time in M:SS or H:MM:SS
function formatTime(seconds: number): string {
  if (!isFinite(seconds) || seconds < 0) return '0:00';
  const total = Math.floor(seconds);
  const hours = Math.floor(total / 3600);
  const mins = Math.floor((total % 3600) / 60);
  const secs = total % 60;
  const pad = (n: number) => n.toString().padStart(2, '0');
  return hours > 0 ? `${hours}:${pad(mins)}:${pad(secs)}` : `${mins}:${pad(secs)}`;
}

async function togglePlay() {
  if (isCurrent.value) await player.toggle();
  else await start();
}

// Handle dragging on progress bar
let progressBarRect: DOMRect | null = null;

function calculateSeekPosition(event: MouseEvent): number {
  if (!progressBarRect || !duration.value) return 0;
  const clickX = event.clientX - progressBarRect.left;
  const percentage = Math.max(0, Math.min(1, clickX / progressBarRect.width));
  return percentage * duration.value;
}

async function onProgressMouseDown(event: MouseEvent) {
  const progressBar = event.currentTarget as HTMLElement;
  progressBarRect = progressBar.getBoundingClientRect();
  const target = calculateSeekPosition(event);
  if (!isCurrent.value) {
    // Seeking an episode that is not loaded starts it at that point.
    await start(target);
    return;
  }
  player.seek(target);

  const handleMouseMove = (e: MouseEvent) => {
    if (progressBarRect) player.seek(calculateSeekPosition(e));
  };
  const handleMouseUp = () => {
    progressBarRect = null;
    document.removeEventListener('mousemove', handleMouseMove);
    document.removeEventListener('mouseup', handleMouseUp);
  };
  document.addEventListener('mousemove', handleMouseMove);
  document.addEventListener('mouseup', handleMouseUp);
}

function onProgressKeydown(event: KeyboardEvent) {
  const step = event.key === 'ArrowLeft' ? -5 : event.key === 'ArrowRight' ? 5 : 0;
  if (!step || !isCurrent.value) return;
  event.preventDefault();
  player.skip(step);
}

const progressPercentage = computed(() => {
  if (!duration.value) return 0;
  return Math.min(100, (currentTime.value / duration.value) * 100);
});

function cycleSpeed() {
  player.cycleRate();
}

function onVolumeChange(event: Event) {
  player.setVolume(parseFloat((event.target as HTMLInputElement).value));
}

async function skipBackward() {
  if (!isCurrent.value) await start(Math.max(0, currentTime.value - 10));
  else player.skip(-10);
}

async function skipForward() {
  if (!isCurrent.value) await start(currentTime.value + 10);
  else player.skip(10);
}

// Extract filename from audio URL
const downloadFilename = computed(() => {
  try {
    const url = new URL(props.audioUrl);
    const pathname = url.pathname;
    const filename = pathname.substring(pathname.lastIndexOf('/') + 1);
    if (!filename || !filename.includes('.')) {
      return `${props.articleTitle}.mp3`;
    }
    return filename;
  } catch {
    return `${props.articleTitle}.mp3`;
  }
});
</script>

<template>
  <div
    class="audio-player grid items-center gap-2.5 rounded-lg border border-border bg-bg-secondary p-2.5 @lg:gap-3.5"
    @keydown.enter.stop
    @keydown.space.stop
  >
    <div class="audio-cover relative grid aspect-square min-w-0 place-items-center overflow-hidden rounded bg-accent/10 text-accent" aria-hidden="true">
      <div v-if="sourceMark" class="grid w-full min-w-0 justify-items-center gap-0.5 px-1.5 text-center">
        <span class="audio-source-mark font-semibold leading-none">{{ sourceMark }}</span>
        <span class="block max-w-full truncate text-xs" :title="sourceTitle">{{ sourceTitle }}</span>
      </div>
      <PhMusicNotes v-else :size="22" />
      <img
        v-if="coverUrl && !coverFailed"
        :key="coverUrl"
        :src="coverUrl"
        class="absolute inset-0 size-full object-cover"
        alt=""
        decoding="async"
        @error="coverFailed = true"
      />
    </div>

    <div class="grid min-w-0 gap-0.5">
      <div class="flex items-center justify-between gap-2">
        <div class="flex min-w-0 items-center gap-1.5 text-xs font-semibold text-text-primary">
          <PhHeadphones :size="15" class="shrink-0 text-accent" aria-hidden="true" />
          {{ t('article.audioPlayer.podcastAudio') }}
        </div>
        <a
          :href="audioUrl"
          :download="downloadFilename"
          :aria-label="t('common.contextMenu.downloadAudio')"
          :title="t('common.contextMenu.downloadAudio')"
          class="grid size-7 shrink-0 place-items-center rounded text-text-secondary transition-colors hover:bg-bg-tertiary hover:text-accent"
          target="_blank"
        >
          <PhDownloadSimple :size="15" aria-hidden="true" />
        </a>
      </div>

      <div class="audio-timeline min-w-0">
        <div
          class="relative flex h-4 cursor-pointer items-center"
          role="slider"
          tabindex="0"
          :aria-label="t('article.audioPlayer.seek')"
          :aria-valuemin="0"
          :aria-valuemax="Math.round(duration)"
          :aria-valuenow="Math.round(currentTime)"
          :aria-valuetext="`${formatTime(currentTime)} / ${formatTime(duration)}`"
          @mousedown="onProgressMouseDown"
          @keydown="onProgressKeydown"
        >
          <div class="relative h-1 w-full rounded-full bg-border">
            <!-- Buffered progress -->
            <div
              class="absolute top-0 left-0 h-full rounded-full bg-text-secondary/40 transition-all duration-300"
              :style="{ width: `${Math.min(buffered, 100)}%` }"
            />
            <!-- Played progress -->
            <div
              class="absolute top-0 left-0 h-full bg-accent rounded-full transition-all duration-75"
              :style="{ width: `${progressPercentage}%` }"
            />
            <div
              class="absolute top-1/2 size-2.5 -translate-y-1/2 rounded-full bg-accent"
              :style="{ left: `clamp(0px, ${progressPercentage}% - 5px, 100% - 10px)` }"
            />
            <!-- Loading text indicator -->
            <span
              v-if="isLoading"
              class="absolute left-1/2 -translate-x-1/2 top-1/2 -translate-y-1/2 text-[10px] text-text-secondary font-medium px-2 py-0.5 bg-bg-tertiary/95 rounded-full backdrop-blur-sm whitespace-nowrap z-10"
            >
              {{ t('common.pagination.loading') }}...
            </span>
          </div>
        </div>
        <div class="flex justify-between gap-2 text-xs tabular-nums leading-tight text-text-secondary">
          <span>{{ formatTime(currentTime) }}</span>
          <span>{{ formatTime(duration) }}</span>
        </div>
      </div>

      <div class="flex flex-wrap items-center justify-between gap-x-2 gap-y-1">
        <div class="audio-transport flex items-center gap-0.5">
          <button
            type="button"
            class="relative grid h-8 w-6 shrink-0 place-items-center rounded-md text-text-secondary transition-colors hover:bg-bg-tertiary hover:text-text-primary @sm:w-8"
            :title="t('article.audioPlayer.skipBackward')"
            :aria-label="t('article.audioPlayer.skipBackward')"
            @click="skipBackward"
          >
            <PhArrowCounterClockwise :size="20" aria-hidden="true" />
            <span class="pointer-events-none absolute inset-0 grid place-items-center pt-0.5 text-[8px] font-semibold" aria-hidden="true">10</span>
          </button>
          <button
            type="button"
            class="grid size-8 shrink-0 place-items-center rounded-full bg-accent transition-colors hover:bg-accent/90 @sm:size-9"
            :title="isPlaying ? t('article.audioPlayer.pause') : t('article.audioPlayer.play')"
            :aria-label="isPlaying ? t('article.audioPlayer.pause') : t('article.audioPlayer.play')"
            @click="togglePlay"
          >
            <PhSpinner v-if="isLoading" :size="16" class="animate-spin text-white" aria-hidden="true" />
            <PhPlay v-else-if="!isPlaying" :size="16" weight="fill" class="ms-0.5 text-white" aria-hidden="true" />
            <PhPause v-else :size="16" weight="fill" class="text-white" aria-hidden="true" />
          </button>
          <button
            type="button"
            class="relative grid h-8 w-6 shrink-0 place-items-center rounded-md text-text-secondary transition-colors hover:bg-bg-tertiary hover:text-text-primary @sm:w-8"
            :title="t('article.audioPlayer.skipForward')"
            :aria-label="t('article.audioPlayer.skipForward')"
            @click="skipForward"
          >
            <PhArrowClockwise :size="20" aria-hidden="true" />
            <span class="pointer-events-none absolute inset-0 grid place-items-center pt-0.5 text-[8px] font-semibold" aria-hidden="true">10</span>
          </button>
        </div>

        <div class="audio-options flex items-center gap-2">
          <div class="flex items-center gap-1.5">
            <PhSpeakerHigh :size="14" class="shrink-0 text-text-secondary" aria-hidden="true" />
            <input
              type="range"
              min="0"
              max="1"
              step="0.05"
              :value="volume"
              class="audio-volume h-1 w-8 cursor-pointer appearance-none rounded-full bg-border @sm:w-11 @lg:w-16 [&::-moz-range-thumb]:size-2.5 [&::-moz-range-thumb]:rounded-full [&::-moz-range-thumb]:border-0 [&::-moz-range-thumb]:bg-accent [&::-webkit-slider-thumb]:size-2.5 [&::-webkit-slider-thumb]:appearance-none [&::-webkit-slider-thumb]:rounded-full [&::-webkit-slider-thumb]:bg-accent"
              :style="{ '--volume-progress': `${volume * 100}%` }"
              :aria-valuetext="`${Math.round(volume * 100)}%`"
              :title="t('article.audioPlayer.volume')"
              @input="onVolumeChange"
            />
          </div>
          <button
            type="button"
            class="min-h-7 min-w-10 rounded border border-border bg-bg-primary px-1.5 text-xs font-medium text-text-primary transition-colors hover:bg-bg-tertiary"
            :title="t('article.audioPlayer.playbackSpeed')"
            @click="cycleSpeed"
          >
            <span class="tabular-nums">{{ playbackSpeed }}×</span>
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.audio-player {
  grid-template-columns: clamp(3.5rem, 15cqi, 6rem) minmax(0, 1fr);
}

.audio-source-mark {
  font-size: clamp(1.125rem, 5cqi, 1.75rem);
}

.audio-volume {
  background: linear-gradient(to right, var(--accent-color) var(--volume-progress), var(--border-color) var(--volume-progress));
}
</style>
