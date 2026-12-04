import { CircleAlert, Info, LoaderCircle } from 'lucide-react';
import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { formatDay, formatDayOf, formatTime } from '@/lib/format';
import { DISCONNECT_HELP, INBOX_HELP, mayDisconnect, resultText, sourceName, sourceProblem } from '@/lib/inbox';
import type { FetchResult, InboxSource } from '@/types';
import { CutoffButton } from './inbox-cutoff';
import { DisconnectBlocked, DisconnectButton } from './inbox-disconnect';
import { HelpLink } from './page';

/**
 * A connected source as a card: name, cutoff, last fetch, open
 * suggestions and conflicts, its disturbance by cause, and "Jetzt
 * abholen", "Stichtag ändern" and "Quelle trennen" for those who decide
 * (onFetch, onCutoff and onDisconnect; none without the right). A fixed
 * cutoff says why, and why the source cannot be disconnected. A
 * disconnected source says since when and what that means, with
 * "Wieder anschließen" (onReconnect) instead.
 */
export function SourceCard({
  src,
  fetching,
  onFetch,
  onCutoff,
  onDisconnect,
  onReconnect,
}: {
  src: InboxSource;
  /** A fetch runs (any source): every fetch button, "Stichtag ändern" and "Quelle trennen" are off. */
  fetching: boolean;
  onFetch?: () => void;
  onCutoff?: { done: (text: string) => void; error: (e: unknown) => void };
  onDisconnect?: { done: (text: string) => void; error: (e: unknown) => void };
  onReconnect?: () => void;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const id = useId();
  const name = sourceName(src.name, src.module, lang);
  const problem = sourceProblem(src);
  if (src.disconnected_at) return <DisconnectedCard src={src} name={name} onReconnect={onReconnect} />;
  return (
    <section aria-labelledby={id} id={`quelle-${src.module}`} data-inbox-source={src.module} className="bg-surface-container-low border-outline-variant flex flex-col gap-3 rounded-medium border p-4">
      <h3 id={id} className="text-title-medium break-words">
        {name}
      </h3>
      <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-body-medium">
        <dt className="text-on-surface-variant">{t('inbox.sources.cutoff')}</dt>
        <dd>
          {formatDay(src.cutoff_on, lang)}
          {src.cutoff_fixed && (
            <span className="text-body-small text-on-surface-variant block" data-inbox-cutoff-fixed="">
              {/* Only links fix it: removing the last one frees it again (not after a reversal of the source). */}
              {t((src.counts?.BOOKED ?? 0) > 0 ? 'inbox.cutoff.fixed' : 'inbox.cutoff.fixedLinked')}
            </span>
          )}
        </dd>
        <dt className="text-on-surface-variant">{t('inbox.sources.lastOk')}</dt>
        <dd>{src.last_ok_at ? formatTime(src.last_ok_at, lang) : t('inbox.sources.never')}</dd>
        <dt className="text-on-surface-variant">{t('inbox.sources.open')}</dt>
        <dd className="tabular-nums" data-inbox-open="">
          {src.counts?.NEW ?? 0}
        </dd>
        <dt className="text-on-surface-variant">{t('inbox.sources.conflicts')}</dt>
        <dd className="tabular-nums">{src.conflicts}</dd>
      </dl>
      {problem && (
        <Alert variant={problem.tone === 'error' ? 'destructive' : 'default'}>
          {problem.tone === 'error' ? <CircleAlert aria-hidden="true" /> : <Info aria-hidden="true" />}
          <div className="flex min-w-0 flex-col gap-2">
            <AlertDescription>
              {t(problem.key)}
              {problem.since && src.failing_since && ` ${t('inbox.source.since', { since: formatTime(src.failing_since, lang), count: src.failures })}`}
            </AlertDescription>
            <div className="flex flex-nowrap items-start gap-1">
              <p className="text-body-medium min-w-0" data-inbox-todo="">
                {problem.todo && t(problem.todo)}
              </p>
              <HelpLink href={`${INBOX_HELP}#stoerungen`} iconOnly label={t('inbox.sources.help')} className="-mt-3 shrink-0" />
            </div>
          </div>
        </Alert>
      )}
      <div className="flex flex-wrap gap-2">
        {onFetch && (
          <Button variant="outline" disabled={fetching} onClick={onFetch} aria-label={t('inbox.sources.fetchLabel', { name })}>
            {t('inbox.sources.fetch')}
          </Button>
        )}
        {onCutoff && !src.cutoff_fixed && <CutoffButton src={src} name={name} disabled={fetching} onDone={onCutoff.done} onError={onCutoff.error} />}
        {onDisconnect && mayDisconnect(src) && (
          <DisconnectButton src={src} name={name} disabled={fetching} onDone={onDisconnect.done} onError={onDisconnect.error} />
        )}
        <Button asChild variant="ghost">
          <Link to={`/inbox?source=${encodeURIComponent(src.module)}`} aria-label={t('inbox.sources.showLabel', { name })}>
            {t('inbox.sources.show')}
          </Link>
        </Button>
      </div>
      {onDisconnect && src.cutoff_fixed && <DisconnectBlocked src={src} />}
    </section>
  );
}

/** A disconnected source: since when, what that means, its proposals and "Wieder anschließen" for those who decide. */
function DisconnectedCard({ src, name, onReconnect }: { src: InboxSource; name: string; onReconnect?: () => void }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const id = useId();
  return (
    <section
      aria-labelledby={id}
      id={`quelle-${src.module}`}
      data-inbox-source={src.module}
      data-inbox-disconnected=""
      className="bg-surface-container-low border-outline-variant flex flex-col gap-3 rounded-medium border p-4"
    >
      <h3 id={id} className="text-title-medium break-words">
        {name}
      </h3>
      <p className="text-body-medium" data-inbox-disconnected-since="">
        {t('inbox.disconnected.since', { date: formatDayOf(src.disconnected_at!, lang) })}
      </p>
      <p className="text-body-medium text-on-surface-variant">{t('inbox.disconnected.meaning')}</p>
      <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-body-medium">
        <dt className="text-on-surface-variant">{t('inbox.sources.cutoff')}</dt>
        <dd>{formatDay(src.cutoff_on, lang)}</dd>
        <dt className="text-on-surface-variant">{t('inbox.sources.conflicts')}</dt>
        <dd className="tabular-nums">{src.conflicts}</dd>
      </dl>
      {src.conflicts > 0 && <p className="text-body-medium">{t('inbox.disconnected.conflicts', { count: src.conflicts })}</p>}
      <div className="flex flex-wrap gap-2">
        {onReconnect && (
          <Button variant="outline" onClick={onReconnect} aria-label={t('inbox.disconnected.reconnectLabel', { name })}>
            {t('inbox.disconnected.reconnect')}
          </Button>
        )}
        <Button asChild variant="ghost">
          <Link to={`/inbox?source=${encodeURIComponent(src.module)}&state=IGNORED`} aria-label={t('inbox.sources.showLabel', { name })}>
            {t('inbox.sources.show')}
          </Link>
        </Button>
        <HelpLink href={`${DISCONNECT_HELP}#wieder-anschliessen`} label={t('inbox.disconnected.help')} />
      </div>
    </section>
  );
}

/** While a fetch runs: a polite announcement with a spinner. */
export function FetchProgress() {
  const { t } = useTranslation();
  return (
    <p role="status" className="text-body-medium text-on-surface-variant flex items-center gap-2">
      <LoaderCircle aria-hidden="true" className="size-5 shrink-0 motion-safe:animate-spin" />
      {t('inbox.fetch.running')}
    </p>
  );
}

/** What the last fetch did, one line per source; "Erneut abholen" when a source has more. */
export function FetchResults({
  results,
  names,
  fetching,
  onAgain,
}: {
  results: FetchResult[];
  names: (module: string) => string;
  fetching: boolean;
  onAgain?: () => void;
}) {
  const { t } = useTranslation();
  const more = results.some((r) => r.more);
  return (
    <div role="status" aria-live="polite">
      <Alert>
        <div className="flex min-w-0 flex-col items-start gap-2">
          <p className="text-title-small">{t('inbox.fetch.title')}</p>
          <ul className="flex flex-col gap-1">
            {results.map((r) => {
              const { key, values } = resultText(r);
              return (
                <li key={r.module} className={r.error ? 'text-error' : undefined}>
                  {t(key, { ...values, name: names(r.module) })}
                  {r.more && ` ${t('inbox.fetch.more')}`}
                </li>
              );
            })}
          </ul>
          {more && onAgain && (
            <Button variant="outline" disabled={fetching} onClick={onAgain}>
              {t('inbox.fetch.again')}
            </Button>
          )}
        </div>
      </Alert>
    </div>
  );
}
