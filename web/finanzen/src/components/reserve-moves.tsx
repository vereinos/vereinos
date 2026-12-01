import { Info } from 'lucide-react';
import { type ReactNode, useSyncExternalStore } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { HelpLink } from '@/components/page';
import { formatDay } from '@/lib/format';
import { RESERVE_HISTORY_HELP } from '@/lib/help';
import { formatCents, formatSigned } from '@/lib/money';
import { hintKey } from '@/lib/reserves';
import type { ReserveMove } from '@/types';

// Tables with fixed columns only from 1280 px; below, cards (360 px first).
const XL = '(min-width: 1280px)';
function subscribeXl(notify: () => void) {
  const m = window.matchMedia?.(XL);
  m?.addEventListener('change', notify);
  return () => m?.removeEventListener('change', notify);
}
export function useXl(): boolean {
  return useSyncExternalStore(subscribeXl, () => window.matchMedia?.(XL).matches ?? false);
}

/** The sign a move adds with: an allocation +, a release −, a reversal the opposite of its original. */
export function signedCents(m: Pick<ReserveMove, 'kind' | 'amount_cents' | 'reverses_id'>): number {
  const s = (m.kind === 'RELEASE' ? -1 : 1) * (m.reverses_id ? -1 : 1);
  return s * m.amount_cents;
}

/** The day a move stands at: the decision, for a reversal the day it was recorded. */
export const moveDay = (m: ReserveMove) => m.decided_on ?? m.recorded_at.slice(0, 10);

type T = ReturnType<typeof useTranslation>['t'];

/** What names a move in a sentence: reserve, kind, day and amount. */
export function moveValues(name: string, m: ReserveMove, t: T, lang: string) {
  return { name, kind: t(`reserves.moveKind.${m.kind}`), day: formatDay(moveDay(m), lang), amount: formatCents(m.amount_cents, lang) };
}

/** A link within the app on the screen, at least 48 × 48 px to tap; on paper, where a link is dead, its text alone. */
export function ScreenLink({ to, label, children }: { to: string; label?: string; children: ReactNode }) {
  return (
    <>
      <Link
        to={to}
        aria-label={label}
        className="text-primary inline-flex min-h-12 min-w-12 items-center underline-offset-4 hover:underline focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-ring print:hidden"
      >
        {children}
      </Link>
      <span className="hidden print:inline">{children}</span>
    </>
  );
}

/** A hint at a reserve or a move, smaller than those of the year. */
export function SmallHint({ code, values }: { code: string; values: Record<string, unknown> }) {
  const { t } = useTranslation();
  return (
    <p data-hint={code} className="text-body-small text-on-surface-variant flex items-start gap-2 break-words">
      <Info aria-hidden="true" className="mt-0.5 size-4 shrink-0" />
      <span>
        <span className="sr-only">{t('reserves.hintLabel')} </span>
        {t(hintKey(code), { ...values, code })}
      </span>
    </p>
  );
}

/** The mark of a move recorded after the audit note of its year: a chip with text, not colour alone, and its help. */
export function AfterAuditChip() {
  const { t } = useTranslation();
  return (
    <span className="flex flex-nowrap items-center gap-x-1">
      <Badge variant="tertiary" data-after-audit="" className="min-w-0 shrink whitespace-normal">
        {t('reserves.afterAudit')}
      </Badge>
      <HelpLink href={`${RESERVE_HISTORY_HELP}#nach-pruefung`} label={t('reserves.afterAuditHelp')} iconOnly className="shrink-0" />
    </span>
  );
}

/**
 * Moves of one reserve: cards below 1280 px, a table with fixed columns
 * from there. A reversal names its original when it is among moves. With
 * onReverse every move that may be reversed gets its button.
 */
export function ReserveMoves({
  name,
  moves,
  title,
  level = 4,
  busy = false,
  onReverse,
}: {
  name: string;
  moves: readonly ReserveMove[];
  title: string;
  /** The level of the heading of the cards: 4 in the list of a year, 3 on the page of a reserve. */
  level?: 3 | 4;
  busy?: boolean;
  onReverse?: (m: ReserveMove, from: HTMLElement) => void;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const xl = useXl();
  const Heading = level === 3 ? 'h3' : 'h4';
  const original = (m: ReserveMove) => moves.find((o) => o.id === m.reverses_id);
  const kindText = (m: ReserveMove) => (m.reverses_id ? t('reserves.moveKind.reversal', { kind: t(`reserves.moveKind.${m.kind}`) }) : t(`reserves.moveKind.${m.kind}`));
  const body = (m: ReserveMove) => (m.decided_body ? t(`budget.body.${m.decided_body}`, { defaultValue: m.decided_body }) : '–');
  const detail = (m: ReserveMove) => {
    if (!m.reverses_id) return m.decided_ref ?? '–';
    const o = original(m);
    return (
      <>
        <span className="block">{t('reserves.reason', { reason: m.reason ?? '' })}</span>
        {o && <span className="text-on-surface-variant block">{t('reserves.reverses', moveValues(name, o, t, lang))}</span>}
      </>
    );
  };
  const marks = (m: ReserveMove) => (
    <>
      {m.reversed_by && (
        <Badge variant="outline" data-reversed="" className="ms-2 align-middle">
          {t('reserves.reversed')}
        </Badge>
      )}
      {m.after_audit && <AfterAuditChip />}
      {m.hints.map((code) => (
        <SmallHint key={code} code={code} values={{ last: m.year + 2 }} />
      ))}
    </>
  );
  const action = (m: ReserveMove) =>
    onReverse &&
    !m.reverses_id &&
    !m.reversed_by && (
      <Button variant="outline" disabled={busy} className="print:hidden" aria-label={t('reserves.reverse.label', moveValues(name, m, t, lang))} onClick={(e) => onReverse(m, e.currentTarget)}>
        {t('reserves.reverse.button')}
      </Button>
    );
  if (xl) {
    return (
      <table className="text-body-medium w-full table-fixed border-collapse print:table-auto">
        <caption className="text-title-small text-start">{title}</caption>
        <colgroup>
          <col className="w-32 print:w-auto" />
          <col className="w-56 print:w-auto" />
          <col className="w-48 print:w-auto" />
          <col />
          <col className="w-40 print:w-auto" />
          {onReverse && <col className="w-44 print:hidden" />}
        </colgroup>
        <thead>
          <tr className="text-label-large text-on-surface-variant border-outline-variant border-b">
            <th scope="col" className="p-2 text-start">
              {t('reserves.col.day')}
            </th>
            <th scope="col" className="p-2 text-start">
              {t('reserves.col.kind')}
            </th>
            <th scope="col" className="p-2 text-start">
              {t('reserves.col.body')}
            </th>
            <th scope="col" className="p-2 text-start">
              {t('reserves.col.ref')}
            </th>
            <th scope="col" className="p-2 text-end">
              {t('reserves.col.amount')}
            </th>
            {onReverse && (
              <th scope="col" className="p-2 print:hidden">
                <span className="sr-only">{t('reserves.col.actions')}</span>
              </th>
            )}
          </tr>
        </thead>
        <tbody>
          {moves.map((m) => (
            <tr key={m.id} data-move={m.id} className="border-outline-variant border-b align-top">
              <td className="p-2 whitespace-nowrap">{formatDay(moveDay(m), lang)}</td>
              <td className="p-2 break-words">
                {kindText(m)}
                {marks(m)}
              </td>
              <td className="p-2 break-words">{body(m)}</td>
              <td className="p-2 break-words">{detail(m)}</td>
              <td className="p-2 text-end whitespace-nowrap tabular-nums">{formatSigned(signedCents(m), lang)}</td>
              {onReverse && <td className="p-2 print:hidden">{action(m)}</td>}
            </tr>
          ))}
        </tbody>
      </table>
    );
  }
  return (
    <div className="flex flex-col gap-2">
      <Heading className="text-title-small">{title}</Heading>
      <ul className="flex flex-col gap-2">
        {moves.map((m) => (
          <li key={m.id} data-move={m.id} className="bg-surface border-outline-variant flex flex-col gap-2 rounded-medium border p-3">
            <div className="flex items-start justify-between gap-3">
              <div className="flex min-w-0 flex-col">
                <span className="text-body-large break-words">
                  {kindText(m)}
                  {marks(m)}
                </span>
                <span className="text-body-small text-on-surface-variant break-words">
                  {formatDay(moveDay(m), lang)}
                  {m.decided_body && ` · ${body(m)}`}
                </span>
              </div>
              <span className="text-body-large whitespace-nowrap tabular-nums">{formatSigned(signedCents(m), lang)}</span>
            </div>
            {(m.reverses_id || m.decided_ref) && <p className="text-body-medium break-words">{detail(m)}</p>}
            {action(m) && <div className="flex flex-wrap gap-2">{action(m)}</div>}
          </li>
        ))}
      </ul>
    </div>
  );
}
