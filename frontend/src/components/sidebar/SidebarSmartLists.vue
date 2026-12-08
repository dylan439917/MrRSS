<script setup lang="ts">
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';
import { useAppStore } from '@/stores/app';
import { useSettings } from '@/composables/core/useSettings';
import { withShortcut } from '@/composables/ui/shortcutBindings';
import { useSmartLists, type SmartListFilter } from '@/composables/ui/useSmartLists';

const store = useAppStore();
const { settings } = useSettings();
const { t } = useI18n();
const { items, isActive, select } = useSmartLists();

// Only Unread carries a count: it is the one users act on, and it follows the view.
const unreadCount = computed(() => store.viewUnreadCounts[store.currentView] || 0);

// With a feed or category selected, the list acts as a filter on that
// selection, so it is marked as active without claiming the selection.
const hasScopedSelection = computed(
  () => store.currentFeedId !== null || store.currentCategory !== null
);

function stateFor(id: SmartListFilter): 'current' | 'filter' | undefined {
  if (!isActive(id)) return undefined;
  return hasScopedSelection.value ? 'filter' : 'current';
}

function countFor(id: SmartListFilter): number {
  return id === 'unread' && settings.value.show_unread_counts ? unreadCount.value : 0;
}
</script>

<template>
  <nav class="smart-lists" :aria-label="t('sidebar.smartLists')">
    <button
      v-for="item in items"
      :key="item.id"
      type="button"
      class="smart-lists__item"
      :aria-pressed="isActive(item.id)"
      :data-state="stateFor(item.id)"
      :title="item.shortcut ? withShortcut(item.label, item.shortcut) : item.label"
      @click="select(item.id)"
    >
      <component
        :is="isActive(item.id) ? item.activeIcon || item.icon : item.icon"
        :size="17"
        :weight="isActive(item.id) ? 'fill' : 'regular'"
        class="shrink-0"
      />
      <span class="min-w-0 flex-1 truncate text-start">{{ item.label }}</span>
      <span v-if="countFor(item.id) > 0" class="smart-lists__count">
        {{ countFor(item.id) > 9999 ? '9999+' : countFor(item.id) }}
      </span>
    </button>
  </nav>
</template>

<style scoped>
@reference "../../style.css";

.smart-lists {
  display: flex;
  flex-direction: column;
  gap: 1px;
}

.smart-lists__item {
  @apply flex items-center gap-2 text-sm text-text-primary;
  height: 1.875rem;
  padding-inline: 0.5rem;
  border-radius: var(--radius-md);
  transition: background-color var(--duration-fast) var(--ease-standard);
}

.smart-lists__item > svg {
  color: var(--text-secondary);
}

.smart-lists__item:hover {
  background-color: var(--surface-hover);
}

.smart-lists__item[data-state='current'] {
  background-color: var(--surface-selected);
}

.smart-lists__item[data-state] {
  color: var(--accent-color);
  font-weight: 500;
}

.smart-lists__item[data-state] > svg {
  color: var(--accent-color);
}

.smart-lists__count {
  font-size: 11px;
  font-variant-numeric: tabular-nums;
  color: var(--text-tertiary);
}
</style>
