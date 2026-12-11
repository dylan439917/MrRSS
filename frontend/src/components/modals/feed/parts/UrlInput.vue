<script setup lang="ts">
import { computed, nextTick, ref, useId, useTemplateRef, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { PhLinkSimple, PhArrowsLeftRight, PhWarning } from '@phosphor-icons/vue';
import { useSettings } from '@/composables/core/useSettings';
import { suggestRSSHubRoute, type RSSHubSuggestion } from '@/utils/rsshubSuggest';
import { maskUrlSecrets } from '@/utils/feedAddress';

interface Props {
  modelValue: string;
  mode: 'add' | 'edit';
  isInvalid?: boolean;
  /** Whether rsshub:// routes may be entered; off where the address goes to a server. */
  allowRsshub?: boolean;
  /** The address cannot be changed (feeds of a reader account). */
  readonly?: boolean;
}

const props = withDefaults(defineProps<Props>(), {
  isInvalid: false,
  allowRsshub: true,
  readonly: false,
});

const emit = defineEmits<{
  'update:modelValue': [value: string];
}>();

const { t } = useI18n();
const { settings } = useSettings();

// Local input value for handling
const localValue = ref(props.modelValue);
const input = useTemplateRef<HTMLInputElement>('input');
const inputId = useId();
defineExpose({ focus: () => input.value?.focus() });

// Sync with props.modelValue
watch(
  () => props.modelValue,
  (newValue) => {
    localValue.value = newValue;
  }
);

// A locked address is only shown, so its access key can be masked.
const displayValue = computed(() =>
  props.readonly ? maskUrlSecrets(localValue.value) : localValue.value
);

// Dynamic placeholder
const inputPlaceholder = computed(() =>
  props.allowRsshub ? t('setting.rsshub.urlPlaceholder') : t('modal.feed.feedUrlPlaceholder')
);

// Handle input event - just update local value
function handleInput(event: Event) {
  const target = event.target as HTMLInputElement;
  localValue.value = target.value;
  // Editing the address after a conversion dismisses its note.
  if (conversion.value && target.value !== conversion.value.suggestion.url) conversion.value = null;
  emit('update:modelValue', target.value);
}

// Profile links of networks without feeds are turned into RSSHub routes when
// the address is pasted or committed, never while it is being typed.
const conversion = ref<{ original: string; suggestion: RSSHubSuggestion } | null>(null);
const rsshubEnabled = computed(() => Boolean(settings.value.rsshub_enabled));

function convertProfileLink() {
  if (props.mode !== 'add' || !props.allowRsshub) return;
  const original = localValue.value.trim();
  const suggestion = suggestRSSHubRoute(original);
  if (!suggestion) return;
  conversion.value = { original, suggestion };
  localValue.value = suggestion.url;
  emit('update:modelValue', suggestion.url);
}

function handlePaste() {
  // The pasted text reaches the input after this event.
  void nextTick(convertProfileLink);
}

function keepOriginal() {
  if (!conversion.value) return;
  localValue.value = conversion.value.original;
  emit('update:modelValue', conversion.value.original);
  conversion.value = null;
  input.value?.focus();
}

function openRSSHubSettings() {
  window.dispatchEvent(new CustomEvent('show-settings', { detail: { tab: 'plugins' } }));
}
</script>

<template>
  <div>
    <label :for="inputId" class="mb-1 block text-sm font-medium"
      >{{ t('modal.feed.rssUrl') }}
      <span v-if="props.mode === 'add'" class="text-red-500">*</span></label
    >
    <div class="relative">
      <PhLinkSimple
        :size="17"
        class="pointer-events-none absolute top-1/2 start-3 -translate-y-1/2 text-text-secondary"
        aria-hidden="true"
      />
      <input
        :value="displayValue"
        :id="inputId"
        ref="input"
        type="text"
        inputmode="url"
        autocomplete="url"
        :spellcheck="false"
        required
        :placeholder="inputPlaceholder"
        :readonly="props.readonly || undefined"
        :aria-readonly="props.readonly || undefined"
        class="input-field"
        :aria-invalid="(Boolean(localValue) && props.isInvalid) || undefined"
        @input="handleInput"
        @change="convertProfileLink"
        @paste="handlePaste"
      />
    </div>
    <div v-if="conversion" class="rsshub-note" role="status">
      <p class="flex items-start gap-1.5">
        <PhArrowsLeftRight :size="14" class="mt-0.5 shrink-0" aria-hidden="true" />
        <span>
          {{
            t('modal.feed.rsshubConverted', {
              platform: t(`modal.feed.rsshubPlatform.${conversion.suggestion.platform}`),
            })
          }}
        </span>
      </p>
      <p v-if="!rsshubEnabled" class="rsshub-note__warning flex items-start gap-1.5">
        <PhWarning :size="14" class="mt-0.5 shrink-0" aria-hidden="true" />
        <span>{{ t('modal.feed.rsshubDisabled') }}</span>
      </p>
      <div class="flex flex-wrap gap-x-3 gap-y-1">
        <button type="button" class="rsshub-note__action" @click="keepOriginal">
          {{ t('modal.feed.rsshubKeepOriginal') }}
        </button>
        <button
          v-if="!rsshubEnabled"
          type="button"
          class="rsshub-note__action"
          @click="openRSSHubSettings"
        >
          {{ t('modal.feed.rsshubOpenSettings') }}
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
@reference "../../../../style.css";
.rsshub-note {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  margin-top: 0.5rem;
  padding: 0.5rem 0.75rem;
  border-radius: var(--radius-md);
  background-color: var(--surface-selected);
  font-size: 0.8125rem;
  color: var(--text-primary);
}

.rsshub-note__warning {
  color: var(--overlay-warning);
}

.rsshub-note__action {
  font-weight: 500;
  color: var(--accent-color);
}

.rsshub-note__action:hover {
  text-decoration: underline;
}

.input-field {
  @apply min-h-11 w-full ps-10 pe-3 py-2 border border-border bg-bg-primary text-text-primary text-sm focus:border-accent transition-colors;
  border-radius: var(--ui-radius-control);
}
.input-field[aria-invalid='true'] {
  border-color: var(--overlay-danger);
}
</style>
