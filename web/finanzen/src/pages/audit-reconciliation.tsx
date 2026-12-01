import { useQuery } from '@tanstack/react-query';
import { CircleAlert, CircleCheck, Info, LoaderCircle } from 'lucide-react';
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { HelpLink } from '@/components/page';
import { api, ApiError } from '@/lib/api';
import { formatDay, formatTime } from '@/lib/format';
import { sourceName } from '@/lib/inbox';
import { formatCents } from '@/lib/money';
import { usePermissions } from '@/lib/rights';
import { type AuditReconciliation, RECONCILE_CASH_GROUPS, type ReconcileGroups, type ReconcileSource, type ReconcileVerdict } from '@/types';

/** The help page of the reconciliation (docs/hilfe/<lang>/finanzen-abstimmung.md). */
export const RECONCILE_HELP = '/hilfe/finanzen-abstimmung';
/** The most items of a list (store.MaxAuditList). */
const MAX_LIST = 1000;

/** The query key: its own, so a reload of the audit page does not ask every source again. */
export const reconciliationKey = (year: number) => ['reconciliation', year] as const;

/** The groups a source shows: those with entries, and the two deviations always, so that a 0 says "nothing missing". */
export function shownGroups(g: ReconcileGroups): (keyof ReconcileGroups)[] {
  const cash = RECONCILE_CASH_GROUPS.filter((k) => g[k].count > 0 || k === 'gone');
  return [...cash, ...(g.not_fetched.count > 0 ? (['not_fetched'] as const) : []), 'missing_in_cash'];
}

/** The tone of a verdict: only ok is all clear, deviations a warning. */
function tone(v: ReconcileVerdict): 'ok' | 'warn' | 'neutral' {
  return v === 'ok' ? 'ok' : v === 'deviations' ? 'warn' : 'neutral';
}

/**
 * The reconciliation of the year with the sources of the ledger inbox
 * (F8-iv, #abstimmung of the audit page): asked on its own after the page,
 * live, up to 20 s; only with finanzen.lesen beside finanzen.pruefen. It
 * says "passen zusammen" only when every source answered completely and
 * nothing is open, not fetched, gone or missing.
 */
export function AuditReconciliationSection({ year }: { year: number }) {
  const { t } = useTranslation();
  const may = usePermissions();
  return (
    <section id="abstimmung" aria-labelledby="audit-reconciliation" data-reconciliation="" className="flex scroll-mt-20 flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id="audit-reconciliation" className="text-title-large">
          {t('reconciliation.title')}
        </h2>
        <HelpLink href={`${RECONCILE_HELP}#abstimmung`} label={t('reconciliation.help')} />
      </div>
      <p className="text-body-medium text-on-surface-variant">{t('reconciliation.intro', { year })}</p>
      {may.read ? <Body year={year} /> : <NeedRead />}
    </section>
  );
}

function NeedRead() {
  const { t } = useTranslation();
  return (
    <p data-reconcile-need-read="" className="text-body-medium inline-flex items-start gap-2">
      <Info aria-hidden="true" className="text-on-surface-variant mt-0.5 size-5 shrink-0" />
      <span className="min-w-0 break-words">{t('reconciliation.needRead')}</span>
    </p>
  );
}

function Body({ year }: { year: number }) {
  const { t, i18n } = useTranslation();
  const q = useQuery({
    queryKey: reconciliationKey(year),
    queryFn: () => api.auditReconciliation(year),
    gcTime: 0,
    staleTime: Infinity,
    retry: false,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  });
  const again = (
    <Button type="button" variant="ghost" className="self-start" disabled={q.isFetching} onClick={() => void q.refetch()}>
      {t('reconciliation.again')}
    </Button>
  );
  if (q.isFetching) {
    return (
      <p role="status" className="text-body-medium inline-flex items-start gap-2">
        <LoaderCircle aria-hidden="true" className="text-primary mt-0.5 size-5 shrink-0 animate-spin motion-reduce:animate-none" />
        <span className="min-w-0 break-words">{t('reconciliation.loading')}</span>
      </p>
    );
  }
  if (q.isError) {
    const e = q.error;
    if (e instanceof ApiError && e.status === 403) return <NeedRead />;
    const key = e instanceof ApiError && e.code === 'reconciliation_busy' ? 'reconciliation.busy' : 'reconciliation.failed';
    return (
      <div className="flex flex-col gap-1">
        <p role="alert" className="text-body-medium inline-flex items-start gap-2">
          <CircleAlert aria-hidden="true" className="text-error mt-0.5 size-5 shrink-0" />
          <span className="min-w-0 break-words">{t(key)}</span>
        </p>
        {again}
      </div>
    );
  }
  if (!q.data) return null;
  const r = q.data;
  return (
    <>
      <Verdict r={r} />
      {r.sources.length > 0 && (
        <ul className="flex flex-col gap-3">
          {r.sources.map((s) => (
            <SourceCard key={s.module} s={s} year={r.year} />
          ))}
        </ul>
      )}
      <div className="flex flex-col gap-1">
        {again}
        <p className="text-body-small text-on-surface-variant">{t('reconciliation.checkedAt', { time: formatTime(r.checked_at, i18n.language) })}</p>
      </div>
    </>
  );
}

function Verdict({ r }: { r: AuditReconciliation }) {
  const { t } = useTranslation();
  const k = tone(r.verdict);
  const Icon = k === 'ok' ? CircleCheck : k === 'warn' ? CircleAlert : Info;
  return (
    <p data-reconcile-verdict={r.verdict} className={cn('text-body-large inline-flex items-start gap-2', k === 'warn' && 'text-error')}>
      <Icon aria-hidden="true" className={cn('mt-0.5 size-6 shrink-0', k === 'ok' ? 'text-primary' : k === 'warn' ? 'text-error' : 'text-on-surface-variant')} />
      <span className="min-w-0 break-words">{t(`reconciliation.verdict.${r.verdict}`)}</span>
    </p>
  );
}

/** A hint below the groups: what it means, who can do what, the way there. */
function Hint({ group, children }: { group: string; children: ReactNode }) {
  return (
    <div data-reconcile-hint={group} className="text-body-medium border-outline-variant flex flex-col gap-1 border-t pt-2">
      {children}
    </div>
  );
}

function SourceCard({ s, year }: { s: ReconcileSource; year: number }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const name = sourceName(s.name, s.module, lang);
  const g = s.groups;
  const complete = s.state === 'complete' && g !== null;
  const amount = (cents: number, dir: 'IN' | 'OUT') => `${dir === 'IN' ? '+' : '−'}${formatCents(cents, lang)}`;
  const kindName = (kind: string) => {
    const k = s.kinds?.find((x) => x.kind === kind);
    return k ? sourceName(k.name, kind, lang) : kind;
  };
  const deviation = complete && (g.gone.count > 0 || g.missing_in_cash.count > 0);
  return (
    <li data-reconcile-source={s.module} className="bg-surface-container-low border-outline-variant rounded-medium flex flex-col gap-3 border p-4">
      <h3 className="text-title-medium break-words">{name}</h3>
      <p className={cn('text-body-medium inline-flex items-start gap-2', !complete && 'text-error')} data-reconcile-state={s.state}>
        {complete ? <CircleCheck aria-hidden="true" className="text-primary mt-0.5 size-5 shrink-0" /> : <CircleAlert aria-hidden="true" className="text-error mt-0.5 size-5 shrink-0" />}
        <span className="min-w-0 break-words">{t(`reconciliation.state.${s.state}`)}</span>
      </p>
      {!complete && <p className="text-body-medium break-words">{t(`reconciliation.todo.${s.state}`)}</p>}
      <p className="text-body-medium text-on-surface-variant">{t('reconciliation.cutoff', { day: formatDay(s.cutoff_on, lang) })}</p>
      {complete && (
        <>
          <dl className="text-body-medium flex flex-col gap-1">
            {shownGroups(g).map((k) => {
              const v = g[k];
              const money = 'in_cents' in v ? [v.in_cents > 0 ? amount(v.in_cents, 'IN') : null, v.out_cents > 0 ? amount(v.out_cents, 'OUT') : null].filter(Boolean) : [];
              const warn = (k === 'gone' || k === 'missing_in_cash') && v.count > 0;
              return (
                <div key={k} data-group={k} className={cn('flex flex-wrap justify-between gap-x-3', warn && 'text-error')}>
                  <dt className={cn('min-w-0 break-words', !warn && 'text-on-surface-variant')}>{t(`reconciliation.group.${k}`)}</dt>
                  <dd className="ms-auto text-end tabular-nums">
                    <span>{v.count}</span>
                    {money.length > 0 && <span className="whitespace-nowrap"> · {money.join(' / ')}</span>}
                  </dd>
                </div>
              );
            })}
          </dl>
          {!deviation && g.open.count === 0 && g.not_fetched.count === 0 && <p className="text-body-medium">{t('reconciliation.sourceOk')}</p>}
          {g.missing_in_cash.count > 0 && (
            <Hint group="missing_in_cash">
              <p>{t('reconciliation.hint.missing_in_cash')}</p>
              {s.missing_items.truncated && <p className="text-on-surface-variant">{t('reconciliation.truncated', { max: MAX_LIST, count: s.missing_items.count })}</p>}
              <ul className="flex flex-col gap-1">
                {(s.missing_items.items ?? []).map((m) => (
                  <li key={`${m.id}/${m.rev}`} className="font-mono text-body-small break-all">
                    {t('reconciliation.missingItem', { id: m.id, rev: m.rev })}
                  </li>
                ))}
              </ul>
            </Hint>
          )}
          {g.gone.count > 0 && (
            <Hint group="gone">
              <p>{t('reconciliation.hint.gone')}</p>
              {s.gone_items.truncated && <p className="text-on-surface-variant">{t('reconciliation.truncated', { max: MAX_LIST, count: s.gone_items.count })}</p>}
              <ul className="flex flex-col gap-1">
                {(s.gone_items.items ?? []).map((it) => (
                  <li key={it.n}>
                    <Link to={`/inbox/${it.n}`} className="text-primary inline-flex min-h-12 items-center underline underline-offset-4">
                      {t('reconciliation.goneItem', {
                        day: formatDay(it.date, lang),
                        kind: kindName(it.kind),
                        amount: amount(it.amount_cents, it.direction),
                        state: t(`inbox.state.${it.state}`, { defaultValue: it.state }),
                      })}
                    </Link>
                  </li>
                ))}
              </ul>
            </Hint>
          )}
          {g.not_fetched.count > 0 && (
            <Hint group="not_fetched">
              <p>{t('reconciliation.hint.not_fetched')}</p>
              <Link to={`/inbox#quelle-${encodeURIComponent(s.module)}`} className="text-primary inline-flex min-h-12 items-center self-start underline underline-offset-4">
                {t('reconciliation.toSource', { name })}
              </Link>
            </Hint>
          )}
          {g.open.count > 0 && (
            <Hint group="open">
              <p>{t('reconciliation.hint.open')}</p>
              <Link
                to={`/inbox?source=${encodeURIComponent(s.module)}&year=${year}`}
                className="text-primary inline-flex min-h-12 items-center self-start underline underline-offset-4"
              >
                {t('reconciliation.toOpen', { name, year })}
              </Link>
            </Hint>
          )}
        </>
      )}
    </li>
  );
}
