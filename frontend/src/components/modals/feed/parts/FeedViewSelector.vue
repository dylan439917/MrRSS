<script setup lang="ts">
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';
import BaseSelect from '@/components/common/BaseSelect.vue';
import { useAppStore } from '@/stores/app';
import { FEED_VIEWS, resolveFeedView, type FeedView } from '@/utils/feedView';

export type FeedViewChoice = 'auto' | FeedView;

const props = defineProps<{
  modelValue: FeedViewChoice;
  /** Subscription address; drives the automatic guess. */
  url: string;
  isImageMode?: boolean;
  /** Existing feed, whose recent attachments also inform the guess. */
  feedId?: number;
}>();
const emit = defineEmits<{ 'update:modelValue': [value: FeedViewChoice] }>();

const { t } = useI18n();
const store = useAppStore();

const automatic = computed(() =>
  resolveFeedView(
    { url: props.url.trim(), is_image_mode: props.isImageMode },
    { stats: props.feedId !== undefined ? store.feedMediaStats[props.feedId] : undefined }
  )
);

const options = computed(() => [
  {
    value: 'auto',
    label: t('modal.feed.viewAutomatic', { view: t(`sidebar.view.${automatic.value.view}`) }),
  },
  ...FEED_VIEWS.map((view) => ({ value: view, label: t(`sidebar.view.${view}`) })),
]);
</script>

<template>
  <div class="mb-3 sm:mb-4">
    <label class="mb-1 block text-xs font-semibold text-text-secondary sm:mb-1.5 sm:text-sm">
      {{ t('modal.feed.viewLabel') }}
    </label>
    <BaseSelect
      :model-value="modelValue"
      :options="options"
      :position="'auto'"
      @update:model-value="emit('update:modelValue', $event as FeedViewChoice)"
    />
    <p
      v-if="modelValue === 'auto'"
      class="mt-1 text-xs text-text-tertiary"
      data-testid="feed-view-reason"
    >
      {{ t(`sidebar.view.source.${automatic.source}`) }}
    </p>
  </div>
</template>
