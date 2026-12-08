<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { PhMagnifyingGlass } from '@phosphor-icons/vue';
import { shortcuts, shortcutsEnabled, splitShortcutKeys } from '@/composables/ui/shortcutBindings';
import {
  usePaletteCommands,
  type CommandGroup,
  type PaletteCommand,
} from '@/composables/commands/usePaletteCommands';
import { rankCommands } from '@/utils/commandSearch';

const RECENT_KEY = 'commandPaletteRecent';
const MAX_RECENT = 5;
const MAX_RESULTS = 50;
const GROUP_ORDER: CommandGroup[] = [
  'article',
  'player',
  'views',
  'navigation',
  'actions',
  'feeds',
  'categories',
];

const { t } = useI18n();
const { baseCommands, feedCommands, searchArticles } = usePaletteCommands();

const open = ref(false);
const query = ref('');
const activeIndex = ref(0);
const input = ref<HTMLInputElement | null>(null);
const list = ref<HTMLElement | null>(null);
let opener: HTMLElement | null = null;

function readRecent(): string[] {
  try {
    const value = JSON.parse(localStorage.getItem(RECENT_KEY) || '[]');
    return Array.isArray(value) ? value.filter((id) => typeof id === 'string') : [];
  } catch {
    return [];
  }
}
const recentIds = ref<string[]>(readRecent());

interface Row {
  command: PaletteCommand;
  /** Section heading shown above this row, if it starts a section. */
  heading?: string;
}

const rows = computed<Row[]>(() => {
  const text = query.value.trim();
  if (text) {
    const ranked = rankCommands([...baseCommands.value, ...feedCommands.value], text).slice(
      0,
      MAX_RESULTS
    );
    return [...ranked, searchArticles(text)].map((command) => ({ command }));
  }
  const result: Row[] = [];
  const byId = new Map(baseCommands.value.map((command) => [command.id, command]));
  const recent = recentIds.value
    .map((id) => byId.get(id))
    .filter((command): command is PaletteCommand => !!command);
  recent.forEach((command, index) =>
    result.push({ command, heading: index === 0 ? t('commandPalette.groups.recent') : undefined })
  );
  const shown = new Set(recent.map((command) => command.id));
  for (const group of GROUP_ORDER) {
    const commands = baseCommands.value.filter(
      (command) => command.group === group && !shown.has(command.id)
    );
    commands.forEach((command, index) =>
      result.push({
        command,
        heading: index === 0 ? t(`commandPalette.groups.${group}`) : undefined,
      })
    );
  }
  return result;
});

watch(query, () => (activeIndex.value = 0));
watch(rows, (next) => {
  if (activeIndex.value >= next.length) activeIndex.value = Math.max(0, next.length - 1);
});

function optionId(index: number) {
  return `command-palette-option-${index}`;
}

async function show() {
  opener = document.activeElement instanceof HTMLElement ? document.activeElement : null;
  query.value = '';
  activeIndex.value = 0;
  recentIds.value = readRecent();
  open.value = true;
  await nextTick();
  input.value?.focus();
}

function close(restoreFocus = true) {
  open.value = false;
  if (restoreFocus && opener?.isConnected) opener.focus({ preventScroll: true });
  opener = null;
}

function toggle() {
  if (open.value) close();
  else void show();
}

function remember(id: string) {
  // The article search depends on the query, so it is not a "recent" command.
  if (id === 'search:articles') return;
  recentIds.value = [id, ...recentIds.value.filter((recent) => recent !== id)].slice(0, MAX_RECENT);
  try {
    localStorage.setItem(RECENT_KEY, JSON.stringify(recentIds.value));
  } catch {
    // Not remembering recent commands is harmless.
  }
}

function execute(index: number) {
  const row = rows.value[index];
  if (!row) return;
  remember(row.command.id);
  // Close first so focus is back in the app before the command moves it.
  close(false);
  row.command.run();
}

function move(delta: number) {
  const count = rows.value.length;
  if (!count) return;
  activeIndex.value = (activeIndex.value + delta + count) % count;
  void nextTick(() =>
    list.value
      ?.querySelector(`#${optionId(activeIndex.value)}`)
      ?.scrollIntoView?.({ block: 'nearest' })
  );
}

function onKeydown(event: KeyboardEvent) {
  if (event.isComposing) return;
  switch (event.key) {
    case 'ArrowDown':
      event.preventDefault();
      move(1);
      break;
    case 'ArrowUp':
      event.preventDefault();
      move(-1);
      break;
    case 'Home':
      if (!query.value) {
        event.preventDefault();
        activeIndex.value = 0;
      }
      break;
    case 'End':
      if (!query.value) {
        event.preventDefault();
        activeIndex.value = Math.max(0, rows.value.length - 1);
      }
      break;
    case 'Enter':
      event.preventDefault();
      execute(activeIndex.value);
      break;
    case 'Escape':
      event.preventDefault();
      close();
      break;
    case 'Tab':
      // Focus stays in the palette's only control.
      event.preventDefault();
      break;
    default:
      return;
  }
  // Keep these keys from also reaching the app's shortcuts.
  event.stopPropagation();
}

const keyLabels: Record<string, string> = {
  meta: '⌘',
  ctrl: '⌃',
  alt: '⌥',
  shift: '⇧',
  arrowleft: '←',
  arrowright: '→',
  arrowup: '↑',
  arrowdown: '↓',
  enter: '↵',
  escape: 'Esc',
  space: 'Space',
};

function shortcutKeys(command: PaletteCommand): string[] {
  if (!command.shortcut || !shortcutsEnabled.value) return [];
  const binding = shortcuts.value[command.shortcut];
  if (!binding) return [];
  return splitShortcutKeys(binding).map(
    (key) => keyLabels[key.toLowerCase()] ?? (key.length === 1 ? key.toUpperCase() : key)
  );
}

onMounted(() => window.addEventListener('toggle-command-palette', toggle));
onBeforeUnmount(() => window.removeEventListener('toggle-command-palette', toggle));
defineExpose({ show, close });
</script>

<template>
  <Teleport to="body">
    <Transition
      enter-active-class="transition duration-150 ease-out"
      enter-from-class="opacity-0"
      leave-active-class="transition duration-100 ease-in"
      leave-to-class="opacity-0"
    >
      <div v-if="open" class="palette-scrim" @pointerdown.self="close()">
        <div
          class="palette"
          role="dialog"
          aria-modal="true"
          :aria-label="t('commandPalette.title')"
          @keydown="onKeydown"
        >
          <div class="palette__search">
            <PhMagnifyingGlass :size="18" aria-hidden="true" />
            <input
              ref="input"
              v-model="query"
              type="text"
              role="combobox"
              aria-expanded="true"
              aria-controls="command-palette-list"
              aria-autocomplete="list"
              :aria-activedescendant="rows.length ? optionId(activeIndex) : undefined"
              :aria-label="t('commandPalette.title')"
              :placeholder="t('commandPalette.placeholder')"
              autocomplete="off"
              :spellcheck="false"
            />
          </div>

          <ul
            id="command-palette-list"
            ref="list"
            class="palette__list"
            role="listbox"
            :aria-label="t('commandPalette.title')"
          >
            <template v-for="(row, index) in rows" :key="`${row.command.id}:${index}`">
              <li v-if="row.heading" class="palette__heading" role="presentation">
                {{ row.heading }}
              </li>
              <li
                :id="optionId(index)"
                role="option"
                class="palette__option"
                :aria-selected="index === activeIndex"
                @pointermove="activeIndex = index"
                @click="execute(index)"
              >
                <component :is="row.command.icon" :size="17" class="shrink-0" aria-hidden="true" />
                <span class="min-w-0 flex-1 truncate">{{ row.command.title }}</span>
                <span v-if="query.trim()" class="palette__group">
                  {{ t(`commandPalette.groups.${row.command.group}`) }}
                </span>
                <span
                  v-if="shortcutKeys(row.command).length"
                  class="palette__keys"
                  aria-hidden="true"
                >
                  <kbd v-for="key in shortcutKeys(row.command)" :key="key">{{ key }}</kbd>
                </span>
              </li>
            </template>
          </ul>

          <p class="palette__footer" aria-hidden="true">
            <span><kbd>↑</kbd><kbd>↓</kbd> {{ t('commandPalette.hintMove') }}</span>
            <span><kbd>↵</kbd> {{ t('commandPalette.hintRun') }}</span>
            <span><kbd>Esc</kbd> {{ t('commandPalette.hintClose') }}</span>
          </p>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped>
@reference "../../style.css";

.palette-scrim {
  position: fixed;
  inset: 0;
  z-index: 70;
  display: flex;
  justify-content: center;
  align-items: flex-start;
  padding: 12vh 1rem 1rem;
  background-color: rgb(0 0 0 / 25%);
}

:global(.dark-mode) .palette-scrim {
  background-color: rgb(0 0 0 / 45%);
}

.palette {
  display: flex;
  width: min(38rem, 100%);
  max-height: min(32rem, 76vh);
  flex-direction: column;
  overflow: hidden;
  border: 1px solid var(--glass-border);
  border-radius: var(--radius-xl);
  background-color: var(--surface-raised);
  box-shadow: var(--shadow-lg);
}

.palette__search {
  display: flex;
  align-items: center;
  gap: 0.625rem;
  padding: 0.875rem 1rem;
  border-bottom: 1px solid var(--line-subtle);
  color: var(--text-tertiary);
}

.palette__search input {
  flex: 1;
  min-width: 0;
  border: none;
  background: transparent;
  font-size: 1rem;
  color: var(--text-primary);
}

.palette__search input::placeholder {
  color: var(--text-tertiary);
}

.palette__list {
  flex: 1;
  margin: 0;
  padding: 0.375rem;
  overflow-y: auto;
  list-style: none;
}

.palette__heading {
  padding: 0.625rem 0.625rem 0.25rem;
  font-size: 0.6875rem;
  font-weight: 600;
  letter-spacing: 0.02em;
  text-transform: uppercase;
  color: var(--text-tertiary);
}

.palette__option {
  display: flex;
  align-items: center;
  gap: 0.625rem;
  padding: 0.5rem 0.625rem;
  border-radius: var(--radius-md);
  font-size: 0.875rem;
  color: var(--text-primary);
  cursor: pointer;
}

.palette__option > svg {
  color: var(--text-secondary);
}

.palette__option[aria-selected='true'] {
  background-color: var(--surface-selected);
}

.palette__option[aria-selected='true'] > svg {
  color: var(--accent-color);
}

.palette__group {
  flex-shrink: 0;
  font-size: 0.75rem;
  color: var(--text-tertiary);
}

.palette__keys {
  display: flex;
  flex-shrink: 0;
  gap: 0.2rem;
}

kbd {
  display: inline-grid;
  min-width: 1.25rem;
  height: 1.25rem;
  place-items: center;
  padding: 0 0.3rem;
  border: 1px solid var(--line-strong);
  border-radius: var(--radius-xs);
  background-color: var(--surface-sunken);
  font-family: var(--ui-font-family);
  font-size: 0.6875rem;
  color: var(--text-secondary);
}

.palette__footer {
  display: flex;
  gap: 1rem;
  margin: 0;
  padding: 0.5rem 1rem;
  border-top: 1px solid var(--line-subtle);
  font-size: 0.75rem;
  color: var(--text-tertiary);
}

.palette__footer kbd {
  margin-inline-end: 0.15rem;
}
</style>
