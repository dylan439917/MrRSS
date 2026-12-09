<script setup lang="ts">
import { useI18n } from 'vue-i18n';
import { useAppStore } from '@/stores/app';
import { useSettings } from '@/composables/core/useSettings';
import { withShortcut } from '@/composables/ui/shortcutBindings';
import { VIEW_SELECTIONS, type ViewSelection } from '@/utils/feedView';
import { viewIcons } from './viewIcons';

const props = withDefaults(defineProps<{ orientation?: 'horizontal' | 'vertical' }>(), {
  orientation: 'horizontal',
});

const store = useAppStore();
const { settings } = useSettings();
const { t } = useI18n();

function label(view: ViewSelection): string {
  return t(`sidebar.view.${view}`);
}

function title(view: ViewSelection): string {
  const count = store.viewUnreadCounts[view];
  const base =
    count > 0 ? `${label(view)} · ${t('sidebar.view.unreadCount', { count })}` : label(view);
  return withShortcut(base, ['previousView', 'nextView']);
}

function formatCount(count: number): string {
  return count > 999 ? '999+' : String(count);
}

function onKeydown(event: KeyboardEvent): void {
  const keys =
    props.orientation === 'horizontal' ? ['ArrowLeft', 'ArrowRight'] : ['ArrowUp', 'ArrowDown'];
  const index = keys.indexOf(event.key);
  if (index < 0) return;
  event.preventDefault();
  store.cycleView(index === 0 ? -1 : 1);
  const root = event.currentTarget as HTMLElement;
  requestAnimationFrame(() =>
    root.querySelector<HTMLElement>('[aria-checked="true"]')?.focus({ preventScroll: true })
  );
}
</script>

<template>
  <div
    role="radiogroup"
    :aria-label="t('sidebar.view.label')"
    :aria-orientation="orientation"
    :class="['view-switcher', orientation === 'vertical' ? 'view-switcher--vertical' : '']"
    @keydown="onKeydown"
  >
    <button
      v-for="view in VIEW_SELECTIONS"
      :key="view"
      type="button"
      role="radio"
      class="view-switcher__item"
      :aria-checked="store.currentView === view"
      :tabindex="store.currentView === view ? 0 : -1"
      :aria-label="label(view)"
      :title="title(view)"
      :data-view="view"
      @click="store.setView(view)"
    >
      <component
        :is="viewIcons[view]"
        :size="orientation === 'vertical' ? 22 : 19"
        :weight="store.currentView === view ? 'fill' : 'regular'"
      />
      <span
        v-if="orientation === 'horizontal'"
        class="view-switcher__count"
        :class="{
          'opacity-0': !settings.show_unread_counts || store.viewUnreadCounts[view] === 0,
        }"
        aria-hidden="true"
      >
        {{ formatCount(store.viewUnreadCounts[view]) }}
      </span>
    </button>
  </div>
</template>

<style scoped>
@reference "../../style.css";

.view-switcher {
  display: grid;
  grid-template-columns: repeat(6, minmax(0, 1fr));
  gap: 0.125rem;
}

.view-switcher--vertical {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 0.25rem;
}

.view-switcher__item {
  @apply flex flex-col items-center justify-center text-text-secondary;
  gap: 0.125rem;
  min-width: 0;
  padding-block: 0.375rem 0.25rem;
  border-radius: var(--radius-md);
  transition:
    background-color var(--duration-fast) var(--ease-standard),
    color var(--duration-fast) var(--ease-standard);
}

.view-switcher--vertical .view-switcher__item {
  width: 2.5rem;
  height: 2.5rem;
  padding: 0;
}

.view-switcher__item:hover {
  background-color: var(--surface-hover);
  color: var(--text-primary);
}

.view-switcher__item[aria-checked='true'] {
  background-color: var(--surface-selected);
  color: var(--accent-color);
}

.view-switcher__count {
  font-size: 10px;
  line-height: 12px;
  font-variant-numeric: tabular-nums;
  color: var(--text-tertiary);
}

.view-switcher__item[aria-checked='true'] .view-switcher__count {
  color: var(--accent-color);
}
</style>
