<script setup lang="ts">
import type { Component } from 'vue';

/**
 * Empty, error and notice states with one look across the app: an icon, a
 * title, an optional explanation and an optional action.
 */
withDefaults(
  defineProps<{
    icon?: Component;
    title: string;
    description?: string;
    actionLabel?: string;
    tone?: 'neutral' | 'success' | 'error';
    /** Smaller spacing for panels inside lists. */
    compact?: boolean;
  }>(),
  { icon: undefined, description: '', actionLabel: '', tone: 'neutral', compact: false }
);
const emit = defineEmits<{ action: [] }>();
</script>

<template>
  <div
    class="status-panel"
    :class="[`status-panel--${tone}`, { 'status-panel--compact': compact }]"
    :role="tone === 'error' ? 'alert' : 'status'"
  >
    <span v-if="icon" class="status-panel__icon" aria-hidden="true">
      <component :is="icon" :size="compact ? 28 : 36" weight="duotone" />
    </span>
    <p class="status-panel__title">{{ title }}</p>
    <p v-if="description" class="status-panel__description">{{ description }}</p>
    <button v-if="actionLabel" type="button" class="status-panel__action" @click="emit('action')">
      {{ actionLabel }}
    </button>
    <slot />
  </div>
</template>

<style scoped>
.status-panel {
  display: flex;
  min-height: 100%;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 0.375rem;
  padding: 2.5rem 1.5rem;
  text-align: center;
}

.status-panel--compact {
  min-height: 0;
  padding: 1.5rem 1rem;
}

.status-panel__icon {
  display: grid;
  width: 3.5rem;
  height: 3.5rem;
  margin-bottom: 0.375rem;
  place-items: center;
  border-radius: 9999px;
  background-color: var(--surface-hover);
  color: var(--text-tertiary);
}

.status-panel--compact .status-panel__icon {
  width: 2.75rem;
  height: 2.75rem;
}

.status-panel--success .status-panel__icon {
  background-color: color-mix(in srgb, var(--overlay-success) 14%, transparent);
  color: var(--overlay-success);
}

.status-panel--error .status-panel__icon {
  background-color: color-mix(in srgb, var(--overlay-danger) 14%, transparent);
  color: var(--overlay-danger);
}

.status-panel__title {
  margin: 0;
  font-size: 0.9375rem;
  font-weight: 600;
  color: var(--text-primary);
}

.status-panel__description {
  max-width: 24rem;
  margin: 0;
  font-size: 0.8125rem;
  line-height: 1.5;
  color: var(--text-secondary);
}

.status-panel__action {
  margin-top: 0.625rem;
  padding: 0.4rem 0.9rem;
  border-radius: var(--radius-md);
  background-color: var(--accent-fill, var(--accent-color));
  font-size: 0.8125rem;
  font-weight: 600;
  color: var(--text-on-accent);
  transition: opacity var(--duration-fast) var(--ease-standard);
}

.status-panel__action:hover {
  opacity: 0.9;
}
</style>
