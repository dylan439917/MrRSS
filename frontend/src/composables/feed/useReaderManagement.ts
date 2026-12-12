import { useI18n } from 'vue-i18n';
import type { Feed } from '@/types/models';
import { useAppStore } from '@/stores/app';
import { serverCategoryName, serviceName } from '@/composables/feed/useSyncedFeedEdits';

interface Failure {
  reason?: string;
}

/**
 * Unsubscribing synced feeds and managing synced categories. Every change is
 * made on the server first and reported as the server confirmed it; nothing
 * changes here when the server cannot be asked.
 */
export function useReaderManagement() {
  const { t } = useI18n();
  const store = useAppStore();

  function reasonText(body: Failure, service: string): string {
    return t(`modal.feed.manage.reasons.${body?.reason || 'rejected'}`, { service });
  }

  async function post(url: string, body?: unknown): Promise<{ ok: boolean; body: any }> {
    try {
      const res = await fetch(url, {
        method: 'POST',
        headers: body ? { 'Content-Type': 'application/json' } : undefined,
        body: body ? JSON.stringify(body) : undefined,
      });
      return { ok: res.ok, body: await res.json().catch(() => ({})) };
    } catch {
      return { ok: false, body: { reason: 'network' } };
    }
  }

  async function refresh(): Promise<void> {
    await store.fetchFeeds();
    await Promise.all([
      store.fetchArticles(),
      store.fetchUnreadCounts(),
      store.fetchFilterCounts(),
    ]);
  }

  function leave(feedIds: number[]): void {
    if (store.currentFeedId !== null && feedIds.includes(store.currentFeedId)) {
      store.currentFeedId = null;
      store.currentArticleId = null;
    }
  }

  /** Unsubscribes on the server after a confirmation that says what is lost. */
  async function unsubscribe(feed: Feed): Promise<boolean> {
    const service = serviceName(feed);
    const confirmed = await window.showConfirm({
      title: t('modal.feed.manage.unsubscribeTitle', { service }),
      message: t('modal.feed.manage.unsubscribeMessage', { service, name: feed.title }),
      confirmText: t('modal.feed.manage.unsubscribe'),
      cancelText: t('common.action.cancel'),
      isDanger: true,
    });
    if (!confirmed) return false;
    window.showToast(t('modal.feed.manage.unsubscribing', { service }), 'info');
    const { ok, body } = await post(`/api/reader/feeds/unsubscribe?feed_id=${feed.id}`);
    if (!ok) {
      window.showToast(
        t('modal.feed.manage.unsubscribeFailed', { reason: reasonText(body, service) }),
        'error'
      );
      return false;
    }
    leave([feed.id]);
    await refresh();
    window.showToast(t('modal.feed.manage.unsubscribed', { service, name: feed.title }), 'success');
    return true;
  }

  /** Removes the local copy of a feed already unsubscribed on the server. */
  async function forget(feed: Feed): Promise<boolean> {
    const confirmed = await window.showConfirm({
      title: t('modal.feed.manage.forgetTitle'),
      message: t('modal.feed.manage.forgetMessage', {
        service: serviceName(feed),
        name: feed.title,
      }),
      confirmText: t('modal.feed.manage.forget'),
      cancelText: t('common.action.cancel'),
      isDanger: true,
    });
    if (!confirmed) return false;
    try {
      const res = await fetch(`/api/feeds/delete?id=${feed.id}`, { method: 'POST' });
      if (!res.ok) throw new Error(String(res.status));
    } catch {
      window.showToast(t('modal.feed.manage.forgetFailed'), 'error');
      return false;
    }
    leave([feed.id]);
    await refresh();
    window.showToast(t('modal.feed.manage.forgotten'), 'success');
    return true;
  }

  function categoryFeeds(category: string): Feed[] {
    return store.feeds.filter((feed) => feed.category === category);
  }

  /** Renames a synced category on the server; returns its new local name. */
  async function renameCategory(category: string): Promise<string | null> {
    const feeds = categoryFeeds(category);
    if (!feeds.length) return null;
    const service = serviceName(feeds[0]);
    const current = serverCategoryName(category);
    const name = (
      await window.showInput({
        title: t('modal.feed.manage.renameCategory'),
        message: t('modal.feed.manage.renameCategoryMessage', { service }),
        defaultValue: current,
        confirmText: t('common.action.confirm'),
        cancelText: t('common.action.cancel'),
      })
    )?.trim();
    if (!name || name === current) return null;
    const { ok, body } = await post('/api/reader/categories/rename', { category, name });
    if (!ok) {
      window.showToast(
        t('modal.feed.manage.renameFailed', { reason: reasonText(body, service) }),
        'error'
      );
      return null;
    }
    await store.fetchFeeds();
    window.showToast(t('modal.feed.manage.renamed', { service, name }), 'success');
    return (body?.category as string) || name;
  }

  /** Deletes a synced category on the server; its feeds move to the default category. */
  async function deleteCategory(category: string): Promise<boolean> {
    const feeds = categoryFeeds(category);
    if (!feeds.length) return false;
    const service = serviceName(feeds[0]);
    const confirmed = await window.showConfirm({
      title: t('modal.feed.manage.deleteCategoryTitle', {
        service,
        name: serverCategoryName(category),
      }),
      message: t('modal.feed.manage.deleteCategoryMessage', { service, count: feeds.length }),
      confirmText: t('modal.feed.manage.deleteCategory'),
      cancelText: t('common.action.cancel'),
      isDanger: true,
    });
    if (!confirmed) return false;
    const { ok, body } = await post('/api/reader/categories/delete', { category });
    if (!ok) {
      window.showToast(
        t('modal.feed.manage.deleteFailed', { reason: reasonText(body, service) }),
        'error'
      );
      return false;
    }
    await store.fetchFeeds();
    window.showToast(
      t('modal.feed.manage.deleted', {
        service,
        count: Number(body?.moved) || 0,
        category: (body?.default_category as string) || t('modal.feed.manage.defaultCategory'),
      }),
      'success'
    );
    return true;
  }

  return { unsubscribe, forget, renameCategory, deleteCategory };
}
