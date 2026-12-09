import { describe, expect, it, vi } from 'vitest';
import { installSignInRedirect, signInURL } from './signInRedirect';

function fakeWindow(status: number) {
  const assign = vi.fn();
  const target = {
    fetch: vi.fn(async (_input: RequestInfo | URL) => new Response('{}', { status })),
    location: {
      href: 'http://reader.local:1234/?view=social',
      origin: 'http://reader.local:1234',
      pathname: '/',
      search: '?view=social',
      hash: '',
      assign,
    },
  };
  installSignInRedirect(target as unknown as Window);
  return { target, assign };
}

describe('sign-in redirect', () => {
  it('builds a sign-in address that returns to the same view', () => {
    expect(signInURL({ pathname: '/', search: '?view=social', hash: '#x' })).toBe(
      '/login?next=%2F%3Fview%3Dsocial%23x'
    );
  });

  it('sends the reader to sign in when this server answers 401', async () => {
    const { target, assign } = fakeWindow(401);
    const response = await target.fetch('/api/articles?page=1');
    expect(response.status).toBe(401);
    expect(assign).toHaveBeenCalledWith('/login?next=%2F%3Fview%3Dsocial');
    await target.fetch('/api/feeds');
    expect(assign).toHaveBeenCalledTimes(1);
  });
});

describe('sign-in redirect leaves other responses alone', () => {
  it('ignores other statuses and other sites', async () => {
    const ok = fakeWindow(200);
    await ok.target.fetch('/api/articles');
    expect(ok.assign).not.toHaveBeenCalled();
    const elsewhere = fakeWindow(401);
    await elsewhere.target.fetch('https://api.example.com/api/thing');
    expect(elsewhere.assign).not.toHaveBeenCalled();
  });
});
