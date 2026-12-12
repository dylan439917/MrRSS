import { reactive } from 'vue';
import { useI18n } from 'vue-i18n';
import type { Feed } from '@/types/models';
import { useAppStore } from '@/stores/app';

/** State of a synced feed's changes, as the server confirmed it. */
export type FeedSyncState = 'synced' | 'pending' | 'failed';

export interface FeedEditOutcome {
  sync_state: FeedSyncState;
  /** Why an edit is pending or failed: rejected, not_applied, not_found, unreachable, timeout, login_failed. */
  reason?: string;
}

// Feeds whose change is being sent right now; shared by the sidebar rows.
const syncingFeeds = reactive(new Set<number>());

/** Server name of a synced feed's local category (without the account suffix). */
export function serverCategoryName(local: string): string {
  return local.replace(/ \((?:FreshRSS|Miniflux)(?: \d+)?\)$/, '');
}

export function serviceName(feed: Pick<Feed, 'sync_provider'>): string {
  return feed.sync_provider === 'miniflux' ? 'Miniflux' : 'FreshRSS';
}

/**
 * Feedback and recovery for edits of synced feeds: a toast that says what
 * the server confirmed, and retry or discard for edits that did not arrive.
 */
export function useSyncedFeedEdits() {
  const { t } = useI18n();
  const store = useAppStore();

  function isSyncing(feedId: number): boolean {
    return syncingFeeds.has(feedId);
  }

  /** Shows what happened to an edit of a synced feed. */
  function announce(outcome: FeedEditOutcome, feed: Pick<Feed, 'sync_provider'>): void {
    const service = serviceName(feed);
    if (outcome.sync_state === 'synced') {
      window.showToast(t('modal.feed.syncedEdit.synced', { service }), 'success');
    } else if (outcome.sync_state === 'pending') {
      window.showToast(t('modal.feed.syncedEdit.pending', { service }), 'info');
    } else {
      window.showToast(
        t('modal.feed.syncedEdit.failed', {
          service,
          reason: t(`modal.feed.syncedEdit.reasons.${outcome.reason || 'rejected'}`, { service }),
        }),
        'error'
      );
    }
  }

  /** Sends a feed's pending or failed edit again. */
  async function retry(feed: Feed): Promise<void> {
    syncingFeeds.add(feed.id);
    try {
      const res = await fetch(`/api/reader/feed-edits/retry?feed_id=${feed.id}`, {
        method: 'POST',
      });
      const body = await res.json().catch(() => ({}));
      if (res.ok) announce(body as FeedEditOutcome, feed);
      else if (body?.reason === 'sync_running')
        window.showToast(
          t('modal.feed.syncedEdit.syncRunning', { service: serviceName(feed) }),
          'info'
        );
      else window.showToast(t('modal.feed.syncedEdit.retryFailed'), 'error');
    } catch {
      window.showToast(t('modal.feed.syncedEdit.retryFailed'), 'error');
    } finally {
      syncingFeeds.delete(feed.id);
      await store.fetchFeeds();
    }
  }

  /** Abandons a feed's unsent edit and shows the server's values again. */
  async function discard(feed: Feed): Promise<void> {
    const confirmed = await window.showConfirm({
      title: t('modal.feed.syncedEdit.discardTitle'),
      message: t('modal.feed.syncedEdit.discardMessage', { service: serviceName(feed) }),
    });
    if (!confirmed) return;
    try {
      const res = await fetch(`/api/reader/feed-edits/discard?feed_id=${feed.id}`, {
        method: 'POST',
      });
      if (!res.ok) throw new Error(String(res.status));
      window.showToast(t('modal.feed.syncedEdit.discarded'), 'success');
    } catch {
      window.showToast(t('modal.feed.syncedEdit.discardFailed'), 'error');
    } finally {
      await store.fetchFeeds();
    }
  }

  /** Marks a feed as being sent while an edit request runs. */
  async function track<T>(feedId: number, work: () => Promise<T>): Promise<T> {
    syncingFeeds.add(feedId);
    try {
      return await work();
    } finally {
      syncingFeeds.delete(feedId);
    }
  }

  return { isSyncing, announce, retry, discard, track };
}
