import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useSearchParams } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { useChargeHistory, useFeeTypes, useMe, useMembers } from '@/api/hooks';
import { CancelDialog, CorrectDialog, OffsetDialog, PaymentDialog, RefundDialog, type Target } from '@/components/booking-dialogs';
import { PageHeader } from '@/components/page';
import { returnReasonText } from '@/components/return-dialog';
import { Empty, ErrorView, Loading, NotFoundPage, statusOf } from '@/components/states';
import { formatDay } from '@/lib/format';
import { departmentsOf } from '@/lib/lookup';
import { nameOf } from '@/lib/members';
import { formatCents } from '@/lib/money';
import { parsePeriod, periodLabel } from '@/lib/period';
import { usePermissions } from '@/lib/rights';
import type { ChargeHistory, HistoryCharge, ItemKey } from '@/types';

/**
 * The open dialog with what it books on, taken when it opens: a 409 or 422
 * loads the history anew and may change the balance, but the dialog stays
 * with its text.
 */
type Dialog =
  | { kind: 'pay'; chargeId: string; openCents: number }
  | { kind: 'offset' | 'refund'; chargeId: string; creditCents: number }
  | { kind: 'cancel'; charge: HistoryCharge; creditAfter: number }
  | { kind: 'correct'; charge: HistoryCharge }
  | null;

const DANGER = 'text-error border-error hover:bg-error/8';

/** The key of /item?member=&fee_type=&period=, or null when one is missing or no period. */
function keyOf(params: URLSearchParams): ItemKey | null {
  const member = params.get('member') ?? '';
  const feeType = params.get('fee_type') ?? '';
  const period = params.get('period') ?? '';
  return member && feeType && parsePeriod(period) ? { member, feeType, period } : null;
}

/** The charge a credit is booked from: the current one, else (all cancelled) the highest revision that is no cancellation. */
export function creditCharge(h: ChargeHistory): string | null {
  if (h.item.current_charge_id) return h.item.current_charge_id;
  const own = h.charges.filter((c) => c.cancels_charge_id === null).sort((a, b) => b.revision - a.revision);
  return own[0]?.id ?? null;
}

/**
 * One item (member, fee type, period): the balance, every charge with its
 * payments as a timeline, and the bookings on it. Nothing is changed or
 * deleted: a cancellation, a correction, an offset or a refund is a new
 * booking, each asked for first.
 */
export function ItemPage() {
  const [params] = useSearchParams();
  const key = keyOf(params);
  if (!key) return <NotFoundPage />;
  return <Item key={`${key.member} ${key.feeType} ${key.period}`} itemKey={key} />;
}

function Item({ itemKey }: { itemKey: ItemKey }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const may = usePermissions();
  const me = useMe();
  const history = useChargeHistory(itemKey);
  const members = useMembers();
  const feeTypes = useFeeTypes();
  const [dialog, setDialog] = useState<Dialog>(null);
  const departments = useMemo(() => new Map(departmentsOf(feeTypes.data ?? []).map((d) => [d.id, d.name])), [feeTypes.data]);

  const name = members.data ? nameOf(members.byId, itemKey.member) : null;
  const who = name ?? t('member.deleted');
  const feeType =
    history.data?.item.kind === 'return_fee'
      ? t('returns.feeType')
      : (feeTypes.data?.find((f) => f.id === itemKey.feeType)?.name ?? t('charges.unknownFeeType'));
  const period = periodLabel(itemKey.period, t, lang);
  const back = `/?period=${itemKey.period.slice(0, 4)}`;

  const header = (
    <PageHeader
      title={members.data ? who : t('item.title')}
      crumbs={[{ label: t('charges.title'), to: back }, { label: t('item.title') }]}
      subtitle={
        history.data
          ? t('charges.cardLine', {
              feeType,
              department: departments.get(history.data.item.department_id) ?? t('charges.unknownDepartment'),
              period,
            })
          : undefined
      }
      help="/hilfe/beitraege#zahlungen"
    />
  );

  if (history.isError && statusOf(history.error) === 404) {
    return (
      <div className="flex flex-col gap-4">
        {header}
        <Empty title={t('item.notFound')} text={t('item.notFoundText')}>
          <Button asChild variant="outline">
            <Link to={back}>{t('nav.toCharges')}</Link>
          </Button>
        </Empty>
      </div>
    );
  }
  const failed = [history, members, feeTypes, me].find((q) => q.isError);
  if (failed) {
    return (
      <div className="flex flex-col gap-4">
        {header}
        <ErrorView error={failed.error} retry={() => void Promise.all([history.refetch(), members.refetch(), feeTypes.refetch(), me.refetch()])} />
      </div>
    );
  }
  if (!history.data || !members.data || !feeTypes.data || !me.data) {
    return (
      <div className="flex flex-col gap-4">
        {header}
        <Loading />
      </div>
    );
  }

  const h = history.data;
  const { item } = h;
  const balance = item.balance_cents;
  const target: Target = { label: t('item.label', { name: who, feeType, period }), today: me.data.today };
  const credit = balance < 0 ? creditCharge(h) : null;
  const close = () => setDialog(null);
  const paid = h.charges.some((c) => c.payments.length > 0);

  const actions = may.manage && (
    <div className="order-last flex flex-col gap-2 sm:order-none sm:flex-row sm:flex-wrap">
      {balance > 0 && item.current_charge_id && (
        <Button className="w-full sm:w-auto" onClick={() => item.current_charge_id && setDialog({ kind: 'pay', chargeId: item.current_charge_id, openCents: balance })}>
          {t('pay.open')}
        </Button>
      )}
      {credit && (
        <>
          <Button className="w-full sm:w-auto" onClick={() => setDialog({ kind: 'offset', chargeId: credit, creditCents: -balance })}>
            {t('offset.open')}
          </Button>
          <Button variant="outline" className="w-full sm:w-auto" onClick={() => setDialog({ kind: 'refund', chargeId: credit, creditCents: -balance })}>
            {t('refund.open')}
          </Button>
        </>
      )}
    </div>
  );

  return (
    <div className="flex flex-col gap-4">
      {header}
      {h.held && (
        <Alert role="status">
          <AlertDescription>{t('item.held')}</AlertDescription>
        </Alert>
      )}
      <section aria-label={t('item.balance')} className="bg-surface-container-low border-outline-variant rounded-medium border p-4">
        <dl className="text-body-medium grid grid-cols-2 gap-x-4 gap-y-1 sm:max-w-md">
          <dt className="text-on-surface-variant">{t('charges.col.charged')}</dt>
          <dd className="text-end tabular-nums">{formatCents(item.charged_cents, lang)}</dd>
          <dt className="text-on-surface-variant">{t('charges.col.paid')}</dt>
          <dd className="text-end tabular-nums">{formatCents(item.paid_cents, lang)}</dd>
          <dt className="text-on-surface-variant">{t('charges.col.balance')}</dt>
          <dd className={`text-title-medium text-end tabular-nums ${balance > 0 ? 'text-error' : balance < 0 ? 'text-primary' : ''}`}>
            {formatCents(balance, lang)}
          </dd>
          <dt className="text-on-surface-variant">{t('charges.col.due')}</dt>
          <dd className="text-end">{formatDay(item.due_on, lang)}</dd>
        </dl>
        {balance < 0 && <p className="text-body-medium text-on-surface-variant mt-2">{t('item.credit', { amount: formatCents(-balance, lang) })}</p>}
        {balance === 0 && <p className="text-body-medium text-on-surface-variant mt-2">{t('item.settled')}</p>}
      </section>
      {actions}
      <section aria-labelledby="item-history" className="flex flex-col gap-3">
        <h2 id="item-history" className="text-title-large">
          {t('item.history')}
        </h2>
        {!paid && <p className="text-body-medium text-on-surface-variant">{t('item.noPayment')}</p>}
        <ol className="flex flex-col gap-3">
          {h.charges.map((c) => (
            <ChargeCard
              key={c.id}
              charge={c}
              manage={may.manage}
              correctable={!h.held && c.id === item.current_charge_id}
              onCancel={() => setDialog({ kind: 'cancel', charge: c, creditAfter: Math.max(0, c.amount_cents - balance) })}
              onCorrect={() => setDialog({ kind: 'correct', charge: c })}
            />
          ))}
        </ol>
      </section>

      {dialog?.kind === 'pay' && <PaymentDialog target={target} chargeId={dialog.chargeId} openCents={dialog.openCents} onClose={close} />}
      {dialog?.kind === 'offset' && (
        <OffsetDialog target={target} member={itemKey.member} fromChargeId={dialog.chargeId} creditCents={dialog.creditCents} onClose={close} />
      )}
      {dialog?.kind === 'refund' && <RefundDialog target={target} chargeId={dialog.chargeId} creditCents={dialog.creditCents} onClose={close} />}
      {dialog?.kind === 'cancel' && (
        <CancelDialog
          chargeId={dialog.charge.id}
          text={[
            t('cancel.confirmText', { revision: dialog.charge.revision, amount: formatCents(dialog.charge.amount_cents, lang), item: target.label }),
            dialog.creditAfter > 0 ? t('cancel.creditAfter', { credit: formatCents(dialog.creditAfter, lang) }) : '',
          ]
            .filter(Boolean)
            .join(' ')}
          onClose={close}
        />
      )}
      {dialog?.kind === 'correct' && (
        <CorrectDialog
          target={target}
          chargeId={dialog.charge.id}
          period={dialog.charge.period}
          amountCents={dialog.charge.amount_cents}
          dueOn={dialog.charge.due_on}
          onClose={close}
        />
      )}
    </div>
  );
}

/** A charge in the timeline: revision or cancellation, amounts, the reduction as copied, its payments and, to manage, its bookings. */
function ChargeCard({
  charge: c,
  manage,
  correctable,
  onCancel,
  onCorrect,
}: {
  charge: HistoryCharge;
  manage: boolean;
  correctable: boolean;
  onCancel: () => void;
  onCorrect: () => void;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const cancellation = c.cancels_charge_id !== null;
  const cancellable = !cancellation && !c.cancelled;
  return (
    <li className="bg-surface-container-low border-outline-variant flex flex-col gap-3 rounded-medium border p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="text-title-medium">{cancellation ? t('item.cancellation', { revision: c.revision }) : t('item.revision', { revision: c.revision })}</h3>
        {c.cancelled && <Badge variant="secondary">{t('item.cancelled')}</Badge>}
      </div>
      <dl className="text-body-medium grid grid-cols-2 gap-x-4 gap-y-1 sm:max-w-md">
        {c.reduction && (
          <>
            <dt className="text-on-surface-variant">{t('item.base')}</dt>
            <dd className="text-end tabular-nums">{formatCents(c.base_cents, lang)}</dd>
            <dt className="text-on-surface-variant">{t('item.reduction')}</dt>
            <dd className="text-end break-words">
              {t('item.reductionValue', {
                name: c.reduction.name,
                value: c.reduction.kind === 'PERCENT' ? t('reductions.percent', { value: c.reduction.value }) : formatCents(c.reduction.value, lang),
              })}
            </dd>
          </>
        )}
        <dt className="text-on-surface-variant">{t('item.amount')}</dt>
        <dd className="text-end tabular-nums">{formatCents(c.amount_cents, lang)}</dd>
        <dt className="text-on-surface-variant">{t('charges.col.due')}</dt>
        <dd className="text-end">{formatDay(c.due_on, lang)}</dd>
        <dt className="text-on-surface-variant">{t('item.created')}</dt>
        <dd className="text-end">{formatDay(c.created_at.slice(0, 10), lang)}</dd>
      </dl>
      {c.payments.length > 0 && (
        <ul aria-label={t('item.payments')} className="border-outline-variant flex flex-col gap-2 border-s-2 ps-3">
          {c.payments.map((p) => (
            <li key={p.id} className="flex flex-col gap-0.5">
              <p className="text-body-medium flex flex-wrap justify-between gap-2">
                <span>
                  {p.method === 'RETURN' && p.return_reason
                    ? t('item.paymentReturnLine', { method: t(`method.${p.method}`), day: formatDay(p.paid_on, lang), ...returnReasonText(t, p.return_reason) })
                    : t('item.paymentLine', { method: t(`method.${p.method}`), day: formatDay(p.paid_on, lang) })}
                </span>
                <span className="tabular-nums">{formatCents(p.amount_cents, lang)}</span>
              </p>
              {p.note && <p className="text-body-small text-on-surface-variant break-words">{p.note}</p>}
            </li>
          ))}
        </ul>
      )}
      {manage && (cancellable || correctable) && (
        <div className="flex flex-col gap-2 sm:flex-row sm:flex-wrap">
          {correctable && (
            <Button variant="outline" className={`w-full sm:w-auto ${DANGER}`} onClick={onCorrect} aria-label={t('correct.openLabel', { revision: c.revision })}>
              {t('correct.open')}
            </Button>
          )}
          {cancellable && (
            <Button variant="outline" className={`w-full sm:w-auto ${DANGER}`} onClick={onCancel} aria-label={t('cancel.openLabel', { revision: c.revision })}>
              {t('cancel.open')}
            </Button>
          )}
        </div>
      )}
    </li>
  );
}
