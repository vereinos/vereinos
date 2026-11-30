import type { Page } from '@playwright/test';

/** The answer of pageFetch: the body read to the end, the headers with names in lower case. */
export interface PageAnswer {
  status: number;
  ok: boolean;
  headers: Record<string, string>;
  text: string;
}

/**
 * One request from inside page, with its session (same origin) and past
 * the cache of the browser, the body sent as JSON if given. The answer is always read to the end: an unread
 * body keeps the request open in Chromium, and every later check of the
 * flow would wait for network idle until its time runs out
 * (docs/browserpruefung.md, "Neuen Ablauf anlegen").
 */
export async function pageFetch(page: Page, method: string, url: string, body?: unknown): Promise<PageAnswer> {
  return page.evaluate(
    async ({ method, url, body }) => {
      const r = await fetch(url, {
        method,
        headers: body === undefined ? {} : { 'Content-Type': 'application/json' },
        body: body === undefined ? undefined : JSON.stringify(body),
        credentials: 'same-origin',
        cache: 'no-store',
      });
      const text = await r.text();
      const headers: Record<string, string> = {};
      r.headers.forEach((value, name) => (headers[name.toLowerCase()] = value));
      return { status: r.status, ok: r.ok, headers, text };
    },
    { method, url, body },
  );
}
