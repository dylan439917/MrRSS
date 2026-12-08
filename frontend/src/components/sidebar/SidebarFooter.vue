<script setup lang="ts">
import { useI18n } from 'vue-i18n';
import { PhGear, PhPlus } from '@phosphor-icons/vue';
import { withShortcut } from '@/composables/ui/shortcutBindings';

const { t } = useI18n();

const addFeed = () => window.dispatchEvent(new CustomEvent('show-add-feed'));
const openSettings = () => window.dispatchEvent(new CustomEvent('show-settings'));
</script>

<template>
  <div class="sidebar-footer">
    <button
      type="button"
      class="sidebar-footer__add"
      :title="withShortcut(t('sidebar.activity.addFeed'), 'addFeed')"
      @click="addFeed"
    >
      <PhPlus :size="16" weight="bold" />
      <span class="truncate">{{ t('sidebar.activity.addFeed') }}</span>
    </button>
    <button
      type="button"
      class="sidebar-footer__icon"
      :title="withShortcut(t('setting.tab.settings'), 'openSettings')"
      :aria-label="t('setting.tab.settings')"
      @click="openSettings"
    >
      <PhGear :size="18" />
    </button>
  </div>
</template>

<style scoped>
@reference "../../style.css";

.sidebar-footer {
  @apply flex shrink-0 items-center gap-1;
  padding: 0.5rem;
  border-top: 1px solid var(--line-subtle);
}

.sidebar-footer__add {
  @apply flex min-w-0 flex-1 items-center gap-2 text-sm text-text-secondary;
  height: 2rem;
  padding-inline: 0.5rem;
  border-radius: var(--radius-md);
  transition:
    background-color var(--duration-fast) var(--ease-standard),
    color var(--duration-fast) var(--ease-standard);
}

.sidebar-footer__icon {
  @apply flex shrink-0 items-center justify-center text-text-secondary;
  width: 2rem;
  height: 2rem;
  border-radius: var(--radius-md);
  transition:
    background-color var(--duration-fast) var(--ease-standard),
    color var(--duration-fast) var(--ease-standard);
}

.sidebar-footer__add:hover,
.sidebar-footer__icon:hover {
  background-color: var(--surface-hover);
  color: var(--text-primary);
}
</style>
