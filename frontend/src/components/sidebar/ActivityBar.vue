<script setup lang="ts">
import { withShortcut } from '@/composables/ui/shortcutBindings';
import { PhPlus, PhGear, PhSidebar } from '@phosphor-icons/vue';
import { useAppStore } from '@/stores/app';
import { useI18n } from 'vue-i18n';
import { useSettings } from '@/composables/core/useSettings';
import { useSmartLists } from '@/composables/ui/useSmartLists';
import SidebarViewSwitcher from './SidebarViewSwitcher.vue';

const store = useAppStore();
const { t } = useI18n();
const { settings } = useSettings();
const { items: navItems, isActive, select } = useSmartLists();

interface Props {
  isFeedListExpanded: boolean;
}

defineProps<Props>();

const emit = defineEmits<{
  'add-feed': [];
  settings: [];
  'toggle-feed-drawer': [];
}>();
</script>

<template>
  <div
    class="smart-activity-bar flex flex-col items-center py-3 bg-bg-tertiary border-r border-border h-full select-none shrink-0 relative z-30"
  >
    <!-- Navigation Items -->
    <div
      class="flex-1 flex flex-col items-center gap-1 w-full overflow-y-auto overflow-x-hidden nav-items-container"
    >
      <TransitionGroup name="nav-item">
        <button
          v-for="item in navItems"
          :key="item.id"
          :class="[
            'relative flex items-center justify-center text-text-secondary flex-shrink-0 transition-all hover:text-accent',
            isActive(item.id) ? 'text-accent' : '',
          ]"
          style="width: 44px; height: 44px"
          :aria-label="item.label"
          :aria-current="isActive(item.id) ? 'page' : undefined"
          :title="item.shortcut ? withShortcut(item.label, item.shortcut) : item.label"
          @click="select(item.id)"
        >
          <!-- Icon -->
          <component
            :is="isActive(item.id) ? item.activeIcon || item.icon : item.icon"
            :size="24"
            :weight="isActive(item.id) ? 'fill' : 'regular'"
            :class="[isActive(item.id) ? 'text-accent' : '', 'transition-colors']"
          />

          <!-- Unread Badge (only for 'all' button) -->
          <span
            v-if="settings.show_unread_counts && item.id === 'all' && store.unreadCounts?.total > 0"
            class="absolute bottom-0.5 right-0.5 min-w-[14px] h-[14px] px-0.5 text-[9px] font-semibold flex items-center justify-center rounded-full bg-accent text-white ring-1 ring-bg-primary"
          >
            {{ store.unreadCounts?.total > 99 ? '99+' : store.unreadCounts?.total }}
          </span>
        </button>
      </TransitionGroup>
      <div class="my-1 h-px w-6 shrink-0 bg-line-strong" aria-hidden="true"></div>
      <SidebarViewSwitcher orientation="vertical" />
    </div>

    <!-- Bottom Actions -->
    <div class="flex flex-col items-center gap-1 mt-auto w-full">
      <button
        class="relative flex items-center justify-center text-text-secondary flex-shrink-0 transition-all hover:text-accent"
        style="width: 44px; height: 44px"
        :title="withShortcut(t('sidebar.activity.addFeed'), 'addFeed')"
        @click="emit('add-feed')"
      >
        <PhPlus :size="24" weight="regular" class="transition-all" />
      </button>

      <!-- Feed List Button -->
      <button
        class="relative flex items-center justify-center text-text-secondary flex-shrink-0 transition-all hover:text-accent"
        style="width: 44px; height: 44px"
        :title="
          withShortcut(
            isFeedListExpanded
              ? t('sidebar.activity.collapseFeedList')
              : t('sidebar.activity.expandFeedList'),
            'toggleFeedList'
          )
        "
        :aria-expanded="isFeedListExpanded"
        @click="emit('toggle-feed-drawer')"
      >
        <PhSidebar :size="24" :weight="isFeedListExpanded ? 'fill' : 'regular'" />
      </button>

      <button
        class="relative flex items-center justify-center text-text-secondary flex-shrink-0 transition-all hover:text-accent"
        style="width: 44px; height: 44px"
        :title="withShortcut(t('setting.tab.settings'), 'openSettings')"
        @click="emit('settings')"
      >
        <PhGear :size="24" weight="regular" class="transition-all" />
      </button>
    </div>
  </div>
</template>

<style scoped>
.smart-activity-bar {
  width: 56px;
  min-width: 56px;
  position: absolute;
  left: 0;
  top: 0;
  bottom: 0;
  z-index: 15;
  /* Prevent layout shift during animations */
  backface-visibility: hidden;
  -webkit-font-smoothing: antialiased;
}

/* Navigation items smooth transitions */
.nav-items-container {
  /* Smooth height transition when items are added/removed */
  transition: height 0.25s cubic-bezier(0.4, 0, 0.2, 1);
  /* Keep scrolling without reserving a native gutter in WKWebView. */
  scrollbar-width: none;
  -ms-overflow-style: none;
}

.nav-items-container::-webkit-scrollbar {
  display: none;
}

/* Nav item enter/leave transitions */
.nav-item-enter-active,
.nav-item-leave-active {
  transition: all 0.25s cubic-bezier(0.4, 0, 0.2, 1);
  will-change: opacity, transform;
}

.nav-item-enter-from {
  opacity: 0;
  transform: scale(0.9) translateY(-10px);
}

.nav-item-leave-to {
  opacity: 0;
  transform: scale(0.9) translateY(10px);
}

.nav-item-move {
  transition: transform 0.25s cubic-bezier(0.4, 0, 0.2, 1);
  will-change: transform;
}

/* Ensure smooth transitions for icon scale changes */
.smart-activity-bar button .ph,
.smart-activity-bar button svg {
  display: block;
  shape-rendering: geometricPrecision;
  transition: color 0.2s ease;
}

/* Improve button hover transition */
.smart-activity-bar button {
  transition:
    color 0.2s ease,
    background-color 0.2s ease;
  will-change: color, background-color;
}

/* Smaller screens (laptops, tablets) */
@media (max-width: 1400px) {
  .smart-activity-bar {
    width: 48px;
    min-width: 48px;
  }

  button[style*='width: 44px'] {
    width: 40px !important;
    height: 40px !important;
  }
}

/* Mobile devices */
@media (max-width: 767px) {
  .smart-activity-bar {
    width: 44px;
    min-width: 44px;
  }

  button[style*='width: 44px'] {
    width: 36px !important;
    height: 36px !important;
  }
}
</style>
