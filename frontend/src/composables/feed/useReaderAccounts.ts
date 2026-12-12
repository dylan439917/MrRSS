import { computed, ref, watch } from 'vue';

/** A place a new subscription can go: the local library or a reader account. */
export interface ReaderAccount {
  id: string;
  kind: 'local' | 'freshrss' | 'miniflux';
  /** Username and server host, or "MrRSS" for the local library. */
  name: string;
  /** Whether adding subscriptions to this account is supported. */
  can_subscribe: boolean;
}

export interface RemoteSubscriptionResult {
  remote_id: string;
  local_feed_id: number;
  title: string;
  url: string;
  category: string;
  articles_loaded: number;
  warning?: string;
  existing_remote_id?: string;
  existing_local_feed_id?: number;
}

/** Why a request to a reader account failed; translated by the interface. */
export type ReaderFailureReason =
  | 'login_failed'
  | 'timeout'
  | 'rejected'
  | 'not_confirmed'
  | 'unreachable'
  | 'account_unsupported'
  | 'account_unavailable'
  | 'invalid_request'
  | 'invalid_url'
  | 'rsshub_route'
  | 'sync_running'
  | 'network';

export type RemoteSubscribeOutcome =
  | { status: 'added'; result: RemoteSubscriptionResult }
  | { status: 'duplicate'; result: RemoteSubscriptionResult }
  | { status: 'failed'; reason: ReaderFailureReason };

async function failureReason(res: Response): Promise<ReaderFailureReason> {
  try {
    const body = await res.json();
    if (typeof body?.reason === 'string') return body.reason as ReaderFailureReason;
  } catch {
    // Fall through to a generic reason.
  }
  return 'unreachable';
}

/**
 * Accounts a subscription can be added to, and the categories of the chosen
 * account. Remote categories come from the server, so local and remote
 * categories never mix.
 */
export function useReaderAccounts() {
  const accounts = ref<ReaderAccount[]>([]);
  const account = ref('local');
  const remoteCategories = ref<string[]>([]);
  const categoriesState = ref<'idle' | 'loading' | 'ready' | 'error'>('idle');
  const categoriesError = ref<ReaderFailureReason | null>(null);

  const selectedAccount = computed(() => accounts.value.find((item) => item.id === account.value));
  const isRemote = computed(
    () => !!selectedAccount.value && selectedAccount.value.kind !== 'local'
  );
  /** Whether there is anything to choose between. */
  const hasChoice = computed(() => accounts.value.length > 1);

  async function loadAccounts(): Promise<void> {
    try {
      const res = await fetch('/api/reader/accounts');
      if (!res.ok) return;
      const list: ReaderAccount[] = await res.json();
      accounts.value = Array.isArray(list) ? list : [];
      // The server lists the default first: a connected FreshRSS account.
      const preferred = accounts.value.find((item) => item.can_subscribe);
      if (preferred) account.value = preferred.id;
    } catch {
      accounts.value = [];
    }
  }

  let categoriesRequest = 0;
  async function loadCategories(): Promise<void> {
    const requestId = ++categoriesRequest;
    if (!isRemote.value) {
      remoteCategories.value = [];
      categoriesState.value = 'idle';
      categoriesError.value = null;
      return;
    }
    categoriesState.value = 'loading';
    categoriesError.value = null;
    try {
      const res = await fetch(
        `/api/reader/categories?account=${encodeURIComponent(account.value)}`
      );
      if (requestId !== categoriesRequest) return;
      if (!res.ok) {
        categoriesError.value = await failureReason(res);
        categoriesState.value = 'error';
        return;
      }
      const folders: { id: string; name: string; default?: boolean }[] = await res.json();
      if (requestId !== categoriesRequest) return;
      // The default category is offered as its own choice ("FreshRSS default
      // category"); listing it again by name ("未分类") would look like a
      // second category.
      remoteCategories.value = folders
        .filter((folder) => !folder.default)
        .map((folder) => folder.name)
        .filter(Boolean);
      categoriesState.value = 'ready';
    } catch {
      if (requestId !== categoriesRequest) return;
      categoriesError.value = 'network';
      categoriesState.value = 'error';
    }
  }
  watch(account, () => void loadCategories());

  async function subscribe(body: {
    url: string;
    title: string;
    category: string;
  }): Promise<RemoteSubscribeOutcome> {
    try {
      const res = await fetch('/api/reader/subscriptions', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ account: account.value, ...body }),
      });
      if (res.ok) return { status: 'added', result: await res.json() };
      if (res.status === 409) {
        const result = await res.json().catch(() => null);
        if (result && typeof result.existing_remote_id === 'string') {
          return { status: 'duplicate', result };
        }
        return { status: 'failed', reason: 'sync_running' };
      }
      return { status: 'failed', reason: await failureReason(res) };
    } catch {
      return { status: 'failed', reason: 'network' };
    }
  }

  return {
    accounts,
    account,
    selectedAccount,
    isRemote,
    hasChoice,
    remoteCategories,
    categoriesState,
    categoriesError,
    loadAccounts,
    loadCategories,
    subscribe,
  };
}
