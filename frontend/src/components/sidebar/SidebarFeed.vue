<script setup lang="ts">
import {
  PhWarningCircle,
  PhEyeSlash,
  PhImage,
  PhDotsSixVertical,
  PhLock,
  PhPushPin,
  PhCloudArrowUp,
  PhCloudSlash,
  PhEyeClosed,
  PhSpinner,
} from '@phosphor-icons/vue';
import type { Feed } from '@/types/models';
import { useSidebarSort } from '@/composables/ui/useSidebarSort';
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';
import { useSettings } from '@/composables/core/useSettings';
import { isRSSHubAddress } from '@/utils/feedAddress';
import FeedIcon from '@/components/common/FeedIcon.vue';
import SettingInfo from '@/components/settings/base/SettingInfo.vue';
import { serviceName, useSyncedFeedEdits } from '@/composables/feed/useSyncedFeedEdits';

const { t } = useI18n();
const { isPinned: isItemPinned } = useSidebarSort();
const { settings } = useSettings();

interface Props {
  feed: Feed;
  isActive: boolean;
  unreadCount: number;
  isEditMode?: boolean;
  level?: number;
  compactMode?: boolean;
}

const props = withDefaults(defineProps<Props>(), {
  isEditMode: false,
  level: 0,
  compactMode: false,
});

const emit = defineEmits<{
  click: [];
  contextmenu: [event: MouseEvent];
  dragstart: [event: Event];
  dragend: [];
}>();

const syncedEdits = useSyncedFeedEdits();
/** Shown for synced feeds whose change has not reached the server yet. */
const syncStatus = computed(() => {
  const feed = props.feed;
  if (!feed.is_freshrss_source) return null;
  const service = serviceName(feed);
  if (feed.remote_state === 'removed') {
    return { kind: 'removed', label: t('modal.feed.manage.removedRemotely', { service }) };
  }
  if (syncedEdits.isSyncing(feed.id)) {
    return { kind: 'syncing', label: t('modal.feed.syncedEdit.state.syncing', { service }) };
  }
  if (feed.sync_state === 'pending') {
    return { kind: 'pending', label: t('modal.feed.syncedEdit.state.pending', { service }) };
  }
  if (feed.sync_state === 'failed') {
    const reason = t(`modal.feed.syncedEdit.reasons.${feed.sync_error || 'rejected'}`, { service });
    return {
      kind: 'failed',
      label: `${t('modal.feed.syncedEdit.state.failed', { service })} ${reason}`,
    };
  }
  if (feed.remote_state === 'hidden') {
    return { kind: 'hidden', label: t('modal.feed.manage.hiddenRemotely', { service }) };
  }
  return null;
});

function getFriendlyErrorMessage(error: string): string {
  if (!error) return '';

  // Network related errors
  if (error.includes('timeout') || error.includes('Timeout')) {
    return t('modal.feed.errorTimeout');
  }
  if (error.includes('connection') || error.includes('Connection')) {
    return t('modal.feed.errorConnection');
  }
  if (error.includes('dns') || error.includes('DNS')) {
    return t('modal.feed.errorDNS');
  }
  if (error.includes('certificate') || error.includes('SSL') || error.includes('TLS')) {
    return t('modal.feed.errorCertificate');
  }

  // HTTP errors
  if (error.includes('404')) {
    return t('modal.feed.errorNotFound');
  }
  if (error.includes('401') || error.includes('403')) {
    return t('modal.feed.errorUnauthorized');
  }
  if (error.includes('500') || error.includes('502') || error.includes('503')) {
    return t('modal.feed.errorServer');
  }

  // Feed format errors
  if (error.includes('XML') || error.includes('parse') || error.includes('invalid')) {
    return t('modal.feed.errorInvalidFormat');
  }

  // Return original error if no specific message found
  return error;
}

function isRSSHubFeed(feed: Feed): boolean {
  return isRSSHubAddress(feed.url, settings.value.rsshub_endpoint);
}

function handleDragStart(event: Event) {
  emit('dragstart', event);
}

function handleDragEnd() {
  emit('dragend');
}
</script>

<template>
  <div
    :class="['feed-item', isActive ? 'active' : '', props.compactMode ? 'compact' : '']"
    :data-feed-id="feed.id"
    :data-level="level || 0"
    :data-pinned="isItemPinned(`feed:${feed.id}`)"
    @click="emit('click')"
    @contextmenu="(e) => emit('contextmenu', e)"
  >
    <PhPushPin v-if="isItemPinned(`feed:${feed.id}`)" :size="12" class="shrink-0 text-accent" />
    <!-- Drag handle (FreshRSS feeds move on the server; other accounts are locked) -->
    <div
      v-if="isEditMode && (!feed.is_freshrss_source || feed.sync_provider === 'freshrss')"
      class="drag-handle"
      draggable="true"
      :title="t('modal.feed.dragToReorder')"
      @dragstart="handleDragStart"
      @dragend="handleDragEnd"
    >
      <PhDotsSixVertical :size="14" />
    </div>

    <!-- Lock icon for synced feeds that cannot be moved yet -->
    <div
      v-if="isEditMode && feed.is_freshrss_source && feed.sync_provider !== 'freshrss'"
      class="freshrss-lock"
      :title="t('setting.freshrss.feedLocked')"
    >
      <PhLock :size="14" />
    </div>

    <FeedIcon :feed="feed" class="w-4 h-4" />
    <span class="truncate flex-1">{{ feed.title }}</span>

    <!-- Unsent changes of a synced feed -->
    <span
      v-if="syncStatus"
      class="feed-sync-state shrink-0"
      :class="`feed-sync-state--${syncStatus.kind}`"
      role="img"
      :aria-label="syncStatus.label"
      :title="syncStatus.label"
      :data-sync-state="syncStatus.kind"
    >
      <PhSpinner v-if="syncStatus.kind === 'syncing'" :size="14" class="animate-spin" />
      <PhCloudArrowUp v-else-if="syncStatus.kind === 'pending'" :size="15" />
      <PhCloudSlash v-else-if="syncStatus.kind === 'removed'" :size="15" />
      <PhEyeClosed v-else-if="syncStatus.kind === 'hidden'" :size="15" />
      <PhWarningCircle v-else :size="15" weight="fill" />
    </span>

    <!-- RSSHub indicator -->
    <img
      v-if="isRSSHubFeed(feed)"
      src="/assets/plugin_icons/rsshub.svg"
      class="w-3.5 h-3.5 shrink-0"
      :title="t('setting.rsshub.feed')"
      alt="RSSHub"
    />
    <PhImage
      v-if="feed.is_image_mode"
      :size="16"
      class="text-accent shrink-0"
      :title="t('setting.feed.imageMode')"
    />
    <PhEyeSlash
      v-if="feed.hide_from_timeline"
      :size="16"
      class="text-text-secondary shrink-0"
      :title="t('setting.reading.hideFromTimeline')"
    />

    <SettingInfo v-if="feed.last_error" :label="t('setting.update.updateFailed')" @click.stop>
      <template #icon>
        <PhWarningCircle
          :size="16"
          class="feed-error-icon text-[var(--overlay-warning)]"
          aria-hidden="true"
        />
      </template>
      <strong class="mb-1 block">{{ t('setting.update.updateFailed') }}</strong>
      {{ getFriendlyErrorMessage(feed.last_error) }}
    </SettingInfo>

    <span v-if="settings.show_unread_counts && unreadCount > 0" class="unread-badge">
      {{ unreadCount }}
    </span>
  </div>
</template>

<style scoped>
@reference "../../style.css";
.feed-sync-state {
  display: inline-flex;
  color: var(--text-tertiary);
}

.feed-sync-state--failed,
.feed-sync-state--removed {
  color: var(--overlay-danger, #d33);
}

.feed-item {
  @apply px-2 sm:px-3 py-1.5 sm:py-2 cursor-pointer rounded-md text-xs sm:text-sm text-text-primary flex items-center gap-1 transition-colors;
}

.feed-item:hover {
  background-color: var(--surface-hover);
}

/* Compact mode: reduce padding and gap */
.feed-item.compact {
  @apply px-1 sm:px-1.5 py-0.5 sm:py-1 gap-0 sm:gap-0.5;
}

/* Indentation for nested feeds */
.feed-item[data-level='1'] {
  padding-left: calc(0.5rem + 1rem);
}

.feed-item[data-level='2'] {
  padding-left: calc(0.5rem + 2rem);
}

.feed-item[data-level='3'] {
  padding-left: calc(0.5rem + 3rem);
}

.feed-item[data-level='4'] {
  padding-left: calc(0.5rem + 4rem);
}

@media (min-width: 640px) {
  .feed-item[data-level='1'] {
    padding-left: calc(0.75rem + 1rem);
  }

  .feed-item[data-level='2'] {
    padding-left: calc(0.75rem + 2rem);
  }

  .feed-item[data-level='3'] {
    padding-left: calc(0.75rem + 3rem);
  }

  .feed-item[data-level='4'] {
    padding-left: calc(0.75rem + 4rem);
  }
}

/* Compact mode indentation */
.feed-item.compact[data-level='1'] {
  padding-left: calc(0.375rem + 1rem);
}

.feed-item.compact[data-level='2'] {
  padding-left: calc(0.375rem + 2rem);
}

.feed-item.compact[data-level='3'] {
  padding-left: calc(0.375rem + 3rem);
}

.feed-item.compact[data-level='4'] {
  padding-left: calc(0.375rem + 4rem);
}

@media (min-width: 640px) {
  .feed-item.compact[data-level='1'] {
    padding-left: calc(0.5rem + 1rem);
  }

  .feed-item.compact[data-level='2'] {
    padding-left: calc(0.5rem + 2rem);
  }

  .feed-item.compact[data-level='3'] {
    padding-left: calc(0.5rem + 3rem);
  }

  .feed-item.compact[data-level='4'] {
    padding-left: calc(0.5rem + 4rem);
  }
}
.feed-item.active {
  @apply text-accent font-medium;
  background-color: var(--surface-selected);
}

/* Dragging state styles */
.feed-item[draggable='true']:active {
  opacity: 0.8;
}
/* Drag ghost image styling - applied during drag */
.feed-item.dragging {
  opacity: 0.5;
  background-color: transparent;
}

.drag-handle {
  @apply cursor-grab text-text-secondary hover:text-accent transition-colors flex items-center justify-center;
  padding: 2px;
  margin-right: 2px;
  border-radius: 2px;
}
.drag-handle:hover {
  background-color: var(--color-bg-tertiary, rgba(0, 0, 0, 0.05));
}
.drag-handle:active {
  cursor: grabbing;
}

.freshrss-lock {
  @apply cursor-not-allowed text-text-secondary transition-colors flex items-center justify-center;
  padding: 2px;
  margin-right: 2px;
  border-radius: 2px;
}

.unread-badge {
  @apply text-[9px] sm:text-[10px] font-medium rounded-full min-w-[14px] sm:min-w-[16px] h-[14px] sm:h-[16px] px-0.5 sm:px-1 flex items-center justify-center;
  font-variant-numeric: tabular-nums;
  background-color: var(--surface-active);
  color: var(--text-secondary);
}
</style>
