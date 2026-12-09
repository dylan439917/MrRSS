<script setup lang="ts">
import { computed, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import BaseModal from '@/components/common/BaseModal.vue';
import ModalFooter from '@/components/common/ModalFooter.vue';
import { useAppStore } from '@/stores/app';
import { FEED_VIEWS, resolveFeedView, type FeedView } from '@/utils/feedView';
import type { Feed } from '@/types/models';
import { viewIcons } from './viewIcons';

const props = defineProps<{ feed: Feed }>();
const emit = defineEmits<{ close: [] }>();

const store = useAppStore();
const { t } = useI18n();

const info = computed(() => store.feedViewInfo.get(props.feed.id));
// What automatic placement would choose, ignoring any manual choice.
const automatic = computed(() =>
  resolveFeedView(props.feed, { stats: store.feedMediaStats[props.feed.id] })
);

type Choice = 'auto' | FeedView;
const choice = ref<Choice>(info.value?.source === 'manual' ? info.value.view : 'auto');
const saving = ref(false);
const unchanged = computed(
  () => choice.value === (info.value?.source === 'manual' ? info.value.view : 'auto')
);

async function save(): Promise<void> {
  if (unchanged.value) {
    emit('close');
    return;
  }
  saving.value = true;
  const ok = await store.setFeedViewOverride(
    props.feed.id,
    choice.value === 'auto' ? null : choice.value
  );
  saving.value = false;
  if (ok) {
    const view = choice.value === 'auto' ? automatic.value.view : choice.value;
    window.showToast(t('sidebar.view.moved', { view: t(`sidebar.view.${view}`) }), 'success');
    emit('close');
  } else {
    window.showToast(t('common.errors.savingSettings'), 'error');
  }
}
</script>

<template>
  <BaseModal size="sm" :loading="saving" :before-close="() => !saving" @close="emit('close')">
    <template #header>
      <h3 class="text-base font-semibold sm:text-lg">{{ t('sidebar.view.showAs') }}</h3>
      <p class="mt-1 break-words text-sm text-text-secondary">{{ feed.title }}</p>
    </template>

    <fieldset class="feed-view-options" :disabled="saving">
      <legend class="sr-only">{{ t('sidebar.view.showAs') }}</legend>
      <label class="feed-view-option">
        <input v-model="choice" type="radio" name="feed-view" value="auto" class="sr-only" />
        <component :is="viewIcons[automatic.view]" :size="18" class="shrink-0" />
        <span class="min-w-0 flex-1">
          <span class="block font-medium">{{ t('sidebar.view.automatic') }}</span>
          <span class="block text-xs text-text-secondary">
            {{
              t('sidebar.view.automaticHint', {
                view: t(`sidebar.view.${automatic.view}`),
                reason: t(`sidebar.view.source.${automatic.source}`),
              })
            }}
          </span>
        </span>
      </label>
      <label v-for="view in FEED_VIEWS" :key="view" class="feed-view-option">
        <input v-model="choice" type="radio" name="feed-view" :value="view" class="sr-only" />
        <component :is="viewIcons[view]" :size="18" class="shrink-0" />
        <span class="min-w-0 flex-1 font-medium">{{ t(`sidebar.view.${view}`) }}</span>
      </label>
    </fieldset>

    <template #footer>
      <ModalFooter
        :secondary-button="{ label: t('common.cancel'), disabled: saving }"
        :primary-button="{ label: t('common.save'), loading: saving }"
        @secondary-click="emit('close')"
        @primary-click="save"
      />
    </template>
  </BaseModal>
</template>

<style scoped>
@reference "../../style.css";

.feed-view-options {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  padding: 0.75rem 1rem 1rem;
}

.feed-view-option {
  @apply flex cursor-pointer items-center gap-3 text-sm text-text-primary;
  padding: 0.5rem 0.75rem;
  border: 1px solid transparent;
  border-radius: var(--radius-md);
  transition: background-color var(--duration-fast) var(--ease-standard);
}

.feed-view-option > svg {
  color: var(--text-secondary);
}

.feed-view-option:hover {
  background-color: var(--surface-hover);
}

.feed-view-option:has(input:checked) {
  background-color: var(--surface-selected);
  border-color: color-mix(in srgb, var(--accent-color) 35%, transparent);
  color: var(--accent-color);
}

.feed-view-option:has(input:checked) > svg {
  color: var(--accent-color);
}

.feed-view-option:has(input:focus-visible) {
  outline: 2px solid color-mix(in srgb, var(--accent-color) 65%, transparent);
  outline-offset: 2px;
}
</style>
