import { ArrowLeft } from 'lucide-react';
import { type KeyboardEvent, useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useLocation, useNavigate, useSearchParams } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { api, ApiError, type Hit, MAX_QUERY, MIN_QUERY } from '@/lib/api';
import { useChat } from '@/lib/context';
import { listTime } from '@/lib/format';
import { snippetParts } from '@/lib/snippet';
import { useTitle } from './conversation-list';
import { useNameText } from './names';

/** Wait after the last keystroke before searching. */
export const SEARCH_DELAY = 300;

type Result =
  | { status: 'idle' } // nothing typed
  | { status: 'short' } // fewer than MIN_QUERY characters or no word
  | { status: 'loading' }
  | { status: 'done'; hits: Hit[]; next: number | null; more: 'idle' | 'loading' | 'failed' }
  | { status: 'failed'; code: string };

/** The text of a search excerpt; only the matched words are wrapped in <mark>, nothing is HTML. */
export function Snippet({ text }: { text: string }) {
  return (
    <>
      {snippetParts(text).map((p, i) =>
        p.mark ? (
          <mark key={i} className="bg-tertiary-container text-on-tertiary-container rounded-extra-small" data-mark>
            {p.text}
          </mark>
        ) : (
          p.text
        ),
      )}
    </>
  );
}

/**
 * Search in the own conversations, in place of the list. The text is
 * only in the field and in the URL of this page (?q=), never stored.
 */
export function SearchPanel() {
  const { t, i18n } = useTranslation();
  const [state, store] = useChat();
  const navigate = useNavigate();
  const location = useLocation();
  const [params, setParams] = useSearchParams();
  const title = useTitle();
  const name = useNameText();
  const fieldId = useId();
  const [text, setText] = useState(() => params.get('q') ?? '');
  const [result, setResult] = useState<Result>({ status: 'idle' });
  const field = useRef<HTMLInputElement>(null);
  const list = useRef<HTMLUListElement>(null);
  const running = useRef<AbortController | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  /** The query of the hits shown, for "more" and "try again". */
  const query = useRef('');

  const stop = () => {
    clearTimeout(timer.current);
    running.current?.abort();
    running.current = null;
  };

  const fail = (e: unknown): string => {
    if (e instanceof ApiError && e.status === 401) {
      store.unauthorized();
      return 'not_signed_in';
    }
    return e instanceof ApiError ? e.code : 'internal';
  };

  const run = async (q: string) => {
    stop();
    const abort = new AbortController();
    running.current = abort;
    query.current = q;
    if (params.get('q') !== q) setParams({ q }, { replace: true });
    setResult({ status: 'loading' });
    try {
      const page = await api.search(q, null, abort.signal);
      if (abort.signal.aborted) return;
      setResult({ status: 'done', hits: page.hits, next: page.next_before, more: 'idle' });
    } catch (e) {
      if (abort.signal.aborted) return;
      const code = fail(e);
      setResult(code === 'bad_query' ? { status: 'short' } : { status: 'failed', code });
    }
  };

  // A new text stops the running query and searches SEARCH_DELAY after
  // the last change; a text from the URL searches at once.
  const first = useRef(true);
  useEffect(() => {
    const q = text.trim();
    const now = first.current;
    first.current = false;
    stop();
    if ([...q].length < MIN_QUERY) {
      setResult(q === '' ? { status: 'idle' } : { status: 'short' });
      if (params.has('q')) setParams({}, { replace: true });
      return;
    }
    if (now) void run(q);
    else timer.current = setTimeout(() => void run(q), SEARCH_DELAY);
    // Only a new text searches; run and the URL are taken as they are now.
  }, [text]);

  useEffect(() => () => stop(), []);

  // A new visit of /suche (also by "/" or Ctrl+K while here) puts the focus in the field.
  useEffect(() => {
    field.current?.focus();
  }, [location.key]);

  const more = async () => {
    if (result.status !== 'done' || result.next === null || result.more === 'loading') return;
    const abort = new AbortController();
    running.current = abort;
    setResult({ ...result, more: 'loading' });
    try {
      const page = await api.search(query.current, result.next, abort.signal);
      if (abort.signal.aborted) return;
      setResult({ status: 'done', hits: [...result.hits, ...page.hits], next: page.next_before, more: 'idle' });
    } catch (e) {
      if (abort.signal.aborted) return;
      fail(e);
      setResult({ ...result, more: 'failed' });
    }
  };

  const hitLinks = () => [...(list.current?.querySelectorAll<HTMLAnchorElement>('a[data-hit]') ?? [])];

  const onFieldKey = (e: KeyboardEvent<HTMLInputElement>) => {
    switch (e.key) {
      case 'Escape':
        e.preventDefault();
        if (text !== '') setText('');
        else navigate('/');
        return;
      case 'Enter': {
        e.preventDefault();
        const q = text.trim();
        if ([...q].length >= MIN_QUERY) void run(q);
        return;
      }
      case 'ArrowDown':
      case 'ArrowUp': {
        const links = hitLinks();
        const to = e.key === 'ArrowDown' ? links[0] : links.at(-1);
        if (to) {
          e.preventDefault();
          to.focus();
        }
        return;
      }
    }
  };

  const onListKey = (e: KeyboardEvent<HTMLUListElement>) => {
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp' && e.key !== 'Escape') return;
    const links = hitLinks();
    const at = links.indexOf(document.activeElement as HTMLAnchorElement);
    if (at < 0) return;
    e.preventDefault();
    if (e.key === 'Escape') field.current?.focus();
    else if (e.key === 'ArrowDown') links[Math.min(at + 1, links.length - 1)]?.focus();
    else if (at === 0) field.current?.focus();
    else links[at - 1]?.focus();
  };

  const titleOf = (id: number) => {
    const c = state.conversations.find((x) => x.id === id);
    return c ? title(c) : t('names.loading');
  };

  const announce =
    result.status === 'done'
      ? result.hits.length === 0
        ? t('search.countNone')
        : t('search.count', { count: result.hits.length })
      : '';

  return (
    <section aria-labelledby="search-title" className="flex min-h-0 flex-1 flex-col" data-search>
      <h1 id="search-title" className="sr-only">
        {t('search.title')}
      </h1>
      <header className="flex items-center gap-1 px-2 py-2">
        <Button variant="ghost" size="icon" aria-label={t('search.close')} onClick={() => navigate('/')}>
          <ArrowLeft aria-hidden="true" />
        </Button>
        <label htmlFor={fieldId} className="sr-only">
          {t('search.label')}
        </label>
        <input
          ref={field}
          id={fieldId}
          type="search"
          value={text}
          maxLength={MAX_QUERY}
          autoComplete="off"
          enterKeyHint="search"
          placeholder={t('search.placeholder')}
          onChange={(e) => setText(e.target.value)}
          onKeyDown={onFieldKey}
          className="bg-surface-container-highest text-on-surface placeholder:text-on-surface-variant text-body-large min-h-12 min-w-0 flex-1 rounded-full px-4 outline-none focus-visible:outline-2 focus-visible:outline-solid focus-visible:outline-ring"
        />
      </header>
      <p role="status" className="sr-only" data-search-status>
        {announce}
      </p>
      {result.status === 'idle' && (
        <div className="flex flex-col gap-2 px-4 py-6" data-search-empty>
          <p className="text-body-large">{t('search.emptyTitle')}</p>
          <p className="text-body-medium text-on-surface-variant">{t('search.emptyText')}</p>
        </div>
      )}
      {result.status === 'short' && (
        <p className="text-body-medium text-on-surface-variant px-4 py-3" data-search-short>
          {t('search.tooShort', { min: MIN_QUERY })}
        </p>
      )}
      {result.status === 'loading' && (
        <p className="text-body-medium text-on-surface-variant px-4 py-3" data-search-loading>
          {t('search.loading')}
        </p>
      )}
      {result.status === 'failed' && (
        <div className="flex flex-col items-start gap-3 px-4 py-3" data-search-failed>
          <p role="alert" className="text-body-large">
            {t(result.code === 'search_timeout' ? 'search.timeout' : 'search.failed')}
          </p>
          <Button variant="outline" onClick={() => void run(query.current)}>
            {t('app.retry')}
          </Button>
        </div>
      )}
      {result.status === 'done' && result.hits.length === 0 && (
        <p className="text-body-large px-4 py-3" data-search-none>
          {t('search.none')}
        </p>
      )}
      {result.status === 'done' && result.hits.length > 0 && (
        <div className="min-h-0 flex-1 overflow-y-auto pb-4">
          <ul ref={list} aria-label={t('search.results')} onKeyDown={onListKey} data-search-hits>
            {result.hits.map((h) => (
              <li key={h.message_id}>
                <Link
                  to={`/c/${h.conversation_id}?m=${h.message_id}`}
                  data-hit={h.message_id}
                  className="hover:bg-on-surface/8 mx-2 flex flex-col gap-0.5 rounded-large px-4 py-2 outline-offset-2 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring"
                >
                  <span className="flex items-baseline gap-2">
                    <span className="text-title-small min-w-0 flex-1 truncate">{titleOf(h.conversation_id)}</span>
                    <time dateTime={h.created_at} className="text-label-small text-on-surface-variant shrink-0">
                      {listTime(h.created_at, i18n.language)}
                    </time>
                  </span>
                  <span className="text-label-medium text-on-surface-variant truncate">{name(h.author_subject)}</span>
                  <span className="text-body-medium line-clamp-2 break-words" data-snippet>
                    <Snippet text={h.snippet} />
                  </span>
                </Link>
              </li>
            ))}
          </ul>
          {result.more === 'failed' && (
            <p role="alert" className="text-error text-body-medium px-4 py-2">
              {t('search.failed')}
            </p>
          )}
          {result.next !== null && (
            <Button variant="ghost" className="mx-4 mt-2" disabled={result.more === 'loading'} onClick={() => void more()}>
              {result.more === 'loading' ? t('search.loadingMore') : t('search.more')}
            </Button>
          )}
        </div>
      )}
    </section>
  );
}
