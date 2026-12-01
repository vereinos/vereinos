import { useInfiniteQuery } from '@tanstack/react-query';
import { ChevronRight } from 'lucide-react';
import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useLocation } from 'react-router';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { Select } from '@vereinos/ui/components/select';
import { useYears } from '@/api/hooks';
import { formatDay } from '@/lib/format';
import { DECIDE_HELP, filtered, inboxApi, inboxKeys, type InboxFilter, openConflict, sourceName } from '@/lib/inbox';
import { formatCents } from '@/lib/money';
import { INBOX_STATES, type InboxItem, type InboxSource } from '@/types';
import { Field } from './field';
import { HelpLink } from './page';
import { Empty, ErrorView, Loading } from './states';

/** The state of a proposal with its reason, as the list and the page show it. */
export function stateLabel(it: Pick<InboxItem, 'state' | 'reason'>, t: (k: string) => string): string {
  const state = t(`inbox.state.${it.state}`);
  return it.reason ? `${state} · ${t(`inbox.reason.${it.reason}`)}` : state;
}

/** The amount with its direction: "+ 111,18 €" for an income, "− 12,00 €" for an expense. */
export function signedAmount(it: Pick<InboxItem, 'direction' | 'amount_cents'>, lang: string): string {
  return `${it.direction === 'IN' ? '+' : '−'} ${formatCents(it.amount_cents, lang)}`;
}

/** The filters of the list; every change goes to the address (setFilter). */
export function InboxFilters({ filter, sources, setFilter }: { filter: InboxFilter; sources: InboxSource[]; setFilter: (f: InboxFilter) => void }) {
  const { t, i18n } = useTranslation();
  const years = useYears();
  const id = useId();
  return (
    <fieldset className="flex min-w-0 flex-col gap-3">
      <legend className="sr-only">{t('inbox.list.filters')}</legend>
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
        <Field label={t('inbox.list.source')}>
          <Select value={filter.source} onChange={(e) => setFilter({ ...filter, source: e.target.value })}>
            <option value="">{t('inbox.list.allSources')}</option>
            {sources.map((s) => (
              <option key={s.module} value={s.module}>
                {sourceName(s.name, s.module, i18n.language)}
              </option>
            ))}
          </Select>
        </Field>
        <Field label={t('inbox.list.state')}>
          <Select value={filter.state} onChange={(e) => setFilter({ ...filter, state: e.target.value as InboxFilter['state'] })}>
            {INBOX_STATES.map((s) => (
              <option key={s} value={s}>
                {t(`inbox.state.${s}`)}
              </option>
            ))}
            <option value="all">{t('inbox.state.all')}</option>
          </Select>
        </Field>
        <Field label={t('inbox.list.year')}>
          <Select value={filter.year === null ? '' : String(filter.year)} onChange={(e) => setFilter({ ...filter, year: e.target.value ? Number(e.target.value) : null })}>
            <option value="">{t('inbox.list.allYears')}</option>
            {[...(years.data ?? [])]
              .sort((a, b) => b.year - a.year)
              .map((y) => (
                <option key={y.year} value={y.year}>
                  {y.year}
                </option>
              ))}
          </Select>
        </Field>
      </div>
      {/* The help icon stays beside its chip, also at 360 px. */}
      <div className="flex flex-nowrap items-center gap-1">
        <label
          htmlFor={`${id}-conflict`}
          className="text-label-large border-outline has-[:checked]:bg-secondary-container has-[:checked]:text-on-secondary-container inline-flex min-h-12 min-w-0 cursor-pointer items-center gap-2 rounded-small border px-4 has-[:checked]:border-transparent has-[:focus-visible]:outline-3 has-[:focus-visible]:outline-ring"
        >
          <input
            id={`${id}-conflict`}
            type="checkbox"
            className="accent-primary size-5 shrink-0"
            checked={filter.conflict}
            onChange={(e) => setFilter({ ...filter, conflict: e.target.checked })}
          />
          {t('inbox.list.conflict')}
        </label>
        <HelpLink href={`${DECIDE_HELP}#konflikt`} label={t('inbox.list.conflictHelp')} iconOnly className="shrink-0" />
      </div>
    </fieldset>
  );
}

/** The proposals of filter, page by page ("Mehr laden" sends the last n as after), each a link to its page. */
export function InboxList({ filter, names, onReset }: { filter: InboxFilter; names: (module: string) => string; onReset: () => void }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const location = useLocation();
  const list = useInfiniteQuery({
    queryKey: inboxKeys.list(filter),
    queryFn: ({ pageParam }) => inboxApi.list(filter, pageParam),
    initialPageParam: undefined as number | undefined,
    getNextPageParam: (last) => (last.more && last.entries.length > 0 ? last.entries[last.entries.length - 1]!.n : undefined),
    gcTime: 0,
    staleTime: 0,
  });
  if (list.isPending) return <Loading />;
  if (list.isError) return <ErrorView error={list.error} retry={() => void list.refetch()} />;
  const items = list.data.pages.flatMap((p) => p.entries);
  if (items.length === 0) {
    return filtered(filter) ? (
      <Empty title={t('inbox.empty.noMatch')} text={t('inbox.empty.noMatchText')}>
        <Button variant="outline" onClick={onReset}>
          {t('inbox.empty.reset')}
        </Button>
      </Empty>
    ) : (
      <Empty title={t('inbox.empty.nothingOpen')} text={t('inbox.empty.nothingOpenText')} />
    );
  }
  return (
    <div className="flex flex-col gap-3">
      <ul className="border-outline-variant divide-outline-variant flex flex-col divide-y rounded-medium border" data-inbox-list="">
        {items.map((it) => (
          <li key={it.n}>
            <Link
              to={`/inbox/${it.n}`}
              state={{ back: location.search }}
              className="hover:bg-surface-container-high flex min-h-12 items-center gap-3 px-4 py-3 focus-visible:outline-3 focus-visible:outline-offset-[-3px] focus-visible:outline-ring"
            >
              <span className="flex min-w-0 flex-1 flex-col gap-1">
                <span className="flex flex-wrap items-baseline justify-between gap-x-3">
                  <span className="text-body-medium text-on-surface-variant">{formatDay(it.date, lang)}</span>
                  <span className="text-title-medium tabular-nums">
                    <span className="sr-only">{t(it.direction === 'IN' ? 'inbox.list.income' : 'inbox.list.expense')} </span>
                    {signedAmount(it, lang)}
                  </span>
                </span>
                <span className="text-body-large break-words">{it.text}</span>
                <span className="flex flex-wrap items-center gap-2">
                  <span className="text-body-small text-on-surface-variant">{names(it.source)}</span>
                  <Badge variant={it.state === 'NEW' ? 'secondary' : 'outline'}>{stateLabel(it, t)}</Badge>
                  {openConflict(it) && <Badge variant="destructive">{t('inbox.list.conflictMark')}</Badge>}
                </span>
              </span>
              <ChevronRight aria-hidden="true" className="text-on-surface-variant size-5 shrink-0" />
            </Link>
          </li>
        ))}
      </ul>
      {list.hasNextPage && (
        <Button variant="outline" className="self-start" disabled={list.isFetchingNextPage} onClick={() => void list.fetchNextPage()}>
          {t('inbox.list.more')}
        </Button>
      )}
    </div>
  );
}
