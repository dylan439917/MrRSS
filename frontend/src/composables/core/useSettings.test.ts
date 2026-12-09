import { afterEach, describe, expect, it, vi } from 'vitest';
import { flushPromises, mount } from '@vue/test-utils';
import { createI18n } from 'vue-i18n';
import { defineComponent, h } from 'vue';
import { useSettings } from './useSettings';

const Row = defineComponent({
  setup() {
    const { settings } = useSettings();
    return () => h('span', settings.value.language);
  },
});

function mountRows(count: number) {
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en: {} } });
  // A functional parent: the rows are the only component in this file.
  const Rows = () =>
    h(
      'div',
      Array.from({ length: count }, () => h(Row))
    );
  return mount(Rows, { global: { plugins: [i18n] } });
}

function settingsFetch() {
  let release: (() => void) | null = null;
  const fetch = vi.fn(
    (_url: string) =>
      new Promise<Response>((resolve) => {
        release = () => resolve(new Response(JSON.stringify({ language: 'zh-CN' })));
      })
  );
  vi.stubGlobal('fetch', fetch);
  return { fetch, release: () => release?.() };
}

afterEach(() => vi.unstubAllGlobals());

describe('settings-updated', () => {
  it('refreshes the shared settings once, however many components use them', async () => {
    const { fetch, release } = settingsFetch();
    const wrapper = mountRows(500);
    window.dispatchEvent(new CustomEvent('settings-updated'));
    window.dispatchEvent(new CustomEvent('settings-updated'));
    expect(fetch).toHaveBeenCalledTimes(1);

    // The second event arrived during the request: one more follows it.
    release();
    await flushPromises();
    expect(fetch).toHaveBeenCalledTimes(2);
    release();
    await flushPromises();
    expect(fetch).toHaveBeenCalledTimes(2);
    expect(wrapper.text()).toContain('zh-CN');
    wrapper.unmount();
  });

  it('ignores auto-save events and stops listening when the last user unmounts', async () => {
    const { fetch, release } = settingsFetch();
    const first = mountRows(3);
    const second = mountRows(2);
    window.dispatchEvent(new CustomEvent('settings-updated', { detail: { autoSave: true } }));
    expect(fetch).not.toHaveBeenCalled();

    first.unmount();
    window.dispatchEvent(new CustomEvent('settings-updated'));
    expect(fetch).toHaveBeenCalledTimes(1);
    release();
    await flushPromises();

    second.unmount();
    window.dispatchEvent(new CustomEvent('settings-updated'));
    expect(fetch).toHaveBeenCalledTimes(1);
  });
});
