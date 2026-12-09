/**
 * Composable for settings management
 */
import { ref, type Ref, onMounted, onUnmounted } from 'vue';
import { useI18n } from 'vue-i18n';
import type { SettingsData } from '@/types/settings';
import type { ThemePreference } from '@/stores/app';
import { parseShortcutSettings } from '@/composables/ui/shortcutBindings';
import { generateInitialSettings, parseSettingsData } from './useSettings.generated';

const sharedSettings: Ref<SettingsData> = ref(generateInitialSettings());

// The settings are shared, so one listener refreshes them for every component
// that uses them. A listener per component made each `settings-updated` event
// (sent after every feed refresh) request the settings once per sidebar row:
// over 2,000 requests with 1,000 feeds.
let settingsListeners = 0;
let refreshInFlight: Promise<void> | null = null;
let refreshAgain = false;

async function fetchSharedSettings(): Promise<SettingsData> {
  const res = await fetch('/api/settings');
  const data = await res.json();
  // Use generated helper to parse settings (alphabetically sorted)
  setSettingsFromRawData(data);
  return sharedSettings.value;
}

/**
 * Re-fetches settings when the backend updates them (e.g. after a feed refresh).
 * Auto-save events are skipped: the settings were just saved from this state,
 * and re-fetching could overwrite what the user is typing.
 */
function handleSettingsUpdated(event: Event) {
  const customEvent = event as CustomEvent<{ autoSave?: boolean }>;
  if (customEvent.detail?.autoSave) return;
  if (refreshInFlight) {
    // The request under way may predate this update: ask once more after it.
    refreshAgain = true;
    return;
  }
  refreshInFlight = fetchSharedSettings()
    .then(() => undefined)
    .catch((e) => {
      console.error('Error re-fetching settings after update:', e);
    })
    .finally(() => {
      refreshInFlight = null;
      if (refreshAgain) {
        refreshAgain = false;
        handleSettingsUpdated(new CustomEvent('settings-updated'));
      }
    });
}

export function setSettingsFromRawData(data: Record<string, string>) {
  sharedSettings.value = parseSettingsData(data);
}

export function useSettings() {
  const { locale } = useI18n();

  const settings = sharedSettings;

  /**
   * Fetch settings from backend
   */
  async function fetchSettings(): Promise<SettingsData> {
    try {
      return await fetchSharedSettings();
    } catch (e) {
      console.error('Error fetching settings:', e);
      throw e;
    }
  }

  /**
   * Apply fetched settings to the app
   */

  function applySettings(data: SettingsData, setTheme: (preference: ThemePreference) => void) {
    // Apply the saved language
    if (data.language) {
      locale.value = data.language;
    }

    // Apply the saved theme
    if (data.theme) {
      setTheme(data.theme as ThemePreference);
    }

    window.dispatchEvent(
      new CustomEvent('shortcuts-changed', {
        detail: { shortcuts: parseShortcutSettings(data.shortcuts) },
      })
    );
  }

  onMounted(() => {
    if (settingsListeners++ === 0)
      window.addEventListener('settings-updated', handleSettingsUpdated);
  });

  onUnmounted(() => {
    if (--settingsListeners === 0)
      window.removeEventListener('settings-updated', handleSettingsUpdated);
  });

  return {
    settings,
    fetchSettings,
    applySettings,
  };
}
