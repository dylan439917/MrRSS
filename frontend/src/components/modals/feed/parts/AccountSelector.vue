<script setup lang="ts">
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';
import BaseSelect from '@/components/common/BaseSelect.vue';
import type { ReaderAccount } from '@/composables/feed/useReaderAccounts';

const props = defineProps<{
  modelValue: string;
  accounts: ReaderAccount[];
}>();
const emit = defineEmits<{ 'update:modelValue': [value: string] }>();
const { t } = useI18n();

const kindLabel = (kind: ReaderAccount['kind']) =>
  kind === 'local' ? t('modal.feed.account.local') : kind === 'freshrss' ? 'FreshRSS' : 'Miniflux';

const options = computed(() =>
  props.accounts.map((account) => ({
    value: account.id,
    label:
      account.kind === 'local'
        ? kindLabel(account.kind)
        : `${kindLabel(account.kind)} · ${account.name}` +
          (account.can_subscribe ? '' : ` (${t('modal.feed.account.unsupported')})`),
    disabled: !account.can_subscribe,
  }))
);

const selected = computed(() => props.accounts.find((account) => account.id === props.modelValue));
</script>

<template>
  <div class="mb-3 sm:mb-4" data-testid="feed-account">
    <label class="mb-1 block text-xs font-semibold text-text-secondary sm:mb-1.5 sm:text-sm">
      {{ t('modal.feed.account.label') }}
    </label>
    <BaseSelect
      :model-value="modelValue"
      :options="options"
      :position="'auto'"
      @update:model-value="emit('update:modelValue', String($event))"
    />
    <p class="mt-1 text-xs text-text-tertiary" data-testid="feed-account-hint">
      {{
        selected?.kind === 'local' || !selected
          ? t('modal.feed.account.localHint')
          : t('modal.feed.account.remoteHint', { service: kindLabel(selected.kind) })
      }}
    </p>
  </div>
</template>
