/**
 * Server mode requires an access token. When a session expires while the
 * reader is open, API requests start failing with 401; send the reader to the
 * sign-in page, which returns here afterwards. The desktop app never answers
 * 401, so this does nothing there.
 */

function isOwnApiRequest(input: RequestInfo | URL): boolean {
  const raw = typeof input === 'string' ? input : input instanceof URL ? input.href : input.url;
  try {
    const url = new URL(raw, window.location.href);
    return url.origin === window.location.origin && url.pathname.startsWith('/api/');
  } catch {
    return false;
  }
}

export function signInURL(location: Pick<Location, 'pathname' | 'search' | 'hash'>): string {
  const next = `${location.pathname}${location.search}${location.hash}`;
  return `/login?next=${encodeURIComponent(next)}`;
}

/** Wraps window.fetch so a 401 from this server's API leads to sign-in. */
export function installSignInRedirect(target: Window = window): void {
  const originalFetch = target.fetch.bind(target);
  // Many requests can fail at once; navigate only once.
  let redirecting = false;
  target.fetch = async (input: RequestInfo | URL, init?: RequestInit) => {
    const response = await originalFetch(input, init);
    if (response.status === 401 && !redirecting && isOwnApiRequest(input)) {
      redirecting = true;
      target.location.assign(signInURL(target.location));
    }
    return response;
  };
}
