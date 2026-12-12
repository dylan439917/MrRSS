// Feed addresses can carry an access key (RSSHub's ?key=). Show them masked;
// the real address is still what is stored and sent.
const secretParam =
  /([?&](?:key|code|access_?key|api_?key|token|access_?token|auth|password|passwd)=)[^&#\s]+/gi;

/** The address with credential values in its query replaced by ***. */
export function maskUrlSecrets(url: string): string {
  return url.replace(secretParam, '$1***');
}

/**
 * Whether a feed comes from RSSHub: an rsshub:// route fetched by MrRSS, or
 * an address on the configured RSSHub instance (feeds a reader server fetches).
 */
export function isRSSHubAddress(url: string, endpoint?: string): boolean {
  if (url.startsWith('rsshub://')) return true;
  if (!endpoint) return false;
  try {
    const base = new URL(endpoint);
    const address = new URL(url);
    const path = base.pathname.replace(/\/$/, '');
    return (
      address.origin === base.origin && (path === '' || address.pathname.startsWith(`${path}/`))
    );
  } catch {
    return false;
  }
}
