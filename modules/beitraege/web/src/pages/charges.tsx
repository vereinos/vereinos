import { useMemo, useState } from 'react';
import type { TFunction } from 'i18next';
import { useTranslation } from 'react-i18next';
import { Link, useLocation, useSearchParams } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { Select } from '@vereinos/ui/components/select';
import { useFeeTypes, useMe, useMembers, useOpenItems } from '@/api/hooks';
import { PaymentDialog } from '@/components/booking-dialogs';
import { Field } from '@/components/field';
import { MemberPicker } from '@/components/member-picker';
import { PageHeader } from '@/components/page';
import { PeriodPicker } from '@/components/period-picker';
import { Empty, ErrorView, Loading } from '@/components/states';
import { formatDay } from '@/lib/format';
import { departmentsOf } from '@/lib/lookup';
import { nameOf } from '@/lib/members';
import { formatCents } from '@/lib/money';
import { parsePeriod, periodLabel, periodString } from '@/lib/period';
import { usePermissions } from '@/lib/rights';
import { DEBIT_PARTS, type SetupClosed, type SetupClosing, type SetupPart } from '@/lib/setup';
import { useWide } from '@/lib/wide';
import { OPEN_ITEM_STATES, type OpenItem, type OpenItemState } from '@/types';

/** The order of the filter "Stand": open items first, all last. */
const STATE_ORDER: OpenItemState[] = ['open', 'credit', 'all'];

/** The page of one item. */
export function itemHref(it: Pick<OpenItem, 'member' | 'fee_type_id' | 'period'>): string {
  return `/item?${new URLSearchParams({ member: it.member, fee_type: it.fee_type_id, period: it.period }).toString()}`;
}

/** What a row of the list shows, in words. */
interface Row {
  key: string;
  name: string | null;
  feeType: string;
  department: string;
  period: string;
  charged: string;
  paid: string;
  balance: string;
  balanceCents: number;
  due: string;
  href: string;
  /** The label of the item in the payment dialog. */
  label: string;
  item: OpenItem;
}

/**
 * The message after the setup wizard closed: with "Fertig" and open steps it
 * names them, and it says when direct debits are not possible yet.
 */
function closedMessage(t: TFunction, lang: string, state: SetupClosing, missing: SetupPart[]): string {
  const parts = [t(state === 'done' && missing.length > 0 ? 'setup.closed.doneMissing' : `setup.closed.${state}`, {
    missing: new Intl.ListFormat(lang, { type: 'conjunction' }).format(missing.map((m) => t(`setup.closed.part.${m}`))),
  })];
  if (missing.some((m) => DEBIT_PARTS.includes(m))) parts.push(t('setup.closed.noDebit'));
  return parts.join(' ');
}

/** The Sollliste: the balance per member, fee type and period, filtered and page by page. */
export function ChargesPage() {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const may = usePermissions();
  const wide = useWide();
  const location = useLocation();
  const { created, ...closed } = (location.state as ({ created?: number } & Partial<SetupClosed>) | null) ?? {};
  const [params, setParams] = useSearchParams();
  const period = parsePeriod(params.get('period') ?? '') ?? { kind: 'YEAR' as const, year: new Date().getFullYear(), part: 1 };
  const within = periodString(period);
  const department = params.get('department') ?? '';
  const feeType = params.get('fee_type') ?? '';
  const member = params.get('member') ?? '';
  const stateParam = params.get('state') ?? 'all';
  const state: OpenItemState = (OPEN_ITEM_STATES as readonly string[]).includes(stateParam) ? (stateParam as OpenItemState) : 'all';

  const feeTypes = useFeeTypes();
  const members = useMembers();
  const me = useMe();
  const items = useOpenItems({ within, state, department: department || undefined, feeType: feeType || undefined, member: member || undefined });
  const [paying, setPaying] = useState<Row | null>(null);

  const set = (changes: Record<string, string>) => {
    const next = new URLSearchParams(params);
    for (const [k, v] of Object.entries(changes)) {
      if (v) next.set(k, v);
      else next.delete(k);
    }
    setParams(next, { replace: true });
  };

  const departments = useMemo(() => departmentsOf(feeTypes.data ?? []), [feeTypes.data]);
  const feeTypeById = useMemo(() => new Map((feeTypes.data ?? []).map((f) => [f.id, f])), [feeTypes.data]);
  const depName = useMemo(() => new Map(departments.map((d) => [d.id, d.name])), [departments]);

  const header = (
    <PageHeader
      title={t('charges.title')}
      help="/hilfe/beitraege#sollstellung"
      actions={
        <>
          <Button asChild variant="outline">
            <Link to={`/report?period=${within}`}>{t('report.title')}</Link>
          </Button>
          {may.manage && (
            <Button asChild>
              <Link to={`/charge-run?period=${within}`}>{t('charges.run')}</Link>
            </Button>
          )}
        </>
      }
    />
  );

  const filters = (
    <section aria-label={t('charges.filters')} className="flex flex-col gap-3">
      <PeriodPicker value={period} onChange={(p) => set({ period: periodString(p) })} />
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
        <Field label={t('charges.department')}>
          <Select value={department} onChange={(e) => set({ department: e.target.value, fee_type: '' })}>
            <option value="">{t('charges.allDepartments')}</option>
            {departments.map((d) => (
              <option key={d.id} value={d.id}>
                {d.name}
              </option>
            ))}
          </Select>
        </Field>
        <Field label={t('charges.feeType')}>
          <Select value={feeType} onChange={(e) => set({ fee_type: e.target.value })}>
            <option value="">{t('charges.allFeeTypes')}</option>
            {(feeTypes.data ?? [])
              .filter((f) => !department || f.department_id === department)
              .map((f) => (
                <option key={f.id} value={f.id}>
                  {department ? f.name : t('charges.feeTypeIn', { name: f.name, department: f.department_name })}
                </option>
              ))}
          </Select>
        </Field>
        <Field label={t('charges.state')}>
          <Select value={state} onChange={(e) => set({ state: e.target.value === 'all' ? '' : e.target.value })}>
            {STATE_ORDER.map((s) => (
              <option key={s} value={s}>
                {t(`charges.stateName.${s}`)}
              </option>
            ))}
          </Select>
        </Field>
      </div>
      <MemberPicker
        label={t('charges.member')}
        members={members.data ?? []}
        value={member}
        onChange={(m) => set({ member: m })}
        none={t('charges.allMembers')}
      />
    </section>
  );

  // The quick button: only to manage, only with something open and a charge to pay on.
  const pay = may.manage && me.data ? (r: Row) => setPaying(r) : undefined;

  let list;
  const failed = [items, feeTypes, members].find((q) => q.isError);
  if (failed) {
    list = <ErrorView error={failed.error} retry={() => void Promise.all([items.refetch(), feeTypes.refetch(), members.refetch()])} />;
  } else if (!items.data || !feeTypes.data || !members.data) {
    list = <Loading />;
  } else {
    const all = items.data.pages.flatMap((p) => p.items);
    const rows: Row[] = all.map((it: OpenItem) => {
      const ft = feeTypeById.get(it.fee_type_id);
      const name = nameOf(members.byId, it.member);
      const feeTypeName = it.kind === 'return_fee' ? t('returns.feeType') : (ft?.name ?? t('charges.unknownFeeType'));
      const periodText = periodLabel(it.period, t, lang);
      return {
        key: `${it.member} ${it.fee_type_id} ${it.period}`,
        name,
        feeType: feeTypeName,
        department: depName.get(it.department_id) ?? t('charges.unknownDepartment'),
        period: periodText,
        charged: formatCents(it.charged_cents, lang),
        paid: formatCents(it.paid_cents, lang),
        balance: formatCents(it.balance_cents, lang),
        balanceCents: it.balance_cents,
        due: formatDay(it.due_on, lang),
        href: itemHref(it),
        label: t('item.label', { name: name ?? t('member.deleted'), feeType: feeTypeName, period: periodText }),
        item: it,
      };
    });
    list =
      rows.length === 0 ? (
        <Empty title={t('charges.empty', { period: periodLabel(within, t, lang) })} text={t(may.manage ? 'charges.emptyManage' : 'charges.emptyRead')} />
      ) : (
        <>
          <p className="text-body-medium text-on-surface-variant" role="status">
            {t(items.hasNextPage ? 'charges.countMore' : 'charges.count', { count: rows.length })}
          </p>
          {wide ? <ChargeTable rows={rows} onPay={pay} /> : <ChargeCards rows={rows} onPay={pay} />}
          {items.hasNextPage && (
            <Button variant="outline" className="self-center" disabled={items.isFetchingNextPage} onClick={() => void items.fetchNextPage()}>
              {t('charges.more')}
            </Button>
          )}
        </>
      );
  }

  return (
    <div className="flex flex-col gap-4">
      {header}
      {closed.setup !== undefined && (
        <Alert role="status">
          <AlertDescription>{closedMessage(t, lang, closed.setup, closed.missing ?? [])}</AlertDescription>
        </Alert>
      )}
      {created !== undefined && (
        <Alert role="status">
          <AlertDescription>{t('run.created', { count: created })}</AlertDescription>
        </Alert>
      )}
      {filters}
      {list}
      {paying?.item.current_charge_id && me.data && (
        <PaymentDialog
          target={{ label: paying.label, today: me.data.today }}
          chargeId={paying.item.current_charge_id}
          openCents={paying.balanceCents}
          onClose={() => setPaying(null)}
        />
      )}
    </div>
  );
}

function payable(r: Row): boolean {
  return r.balanceCents > 0 && r.item.current_charge_id !== null;
}

/** The quick button "Zahlung erfassen" of a row. */
function PayButton({ row, onPay, className }: { row: Row; onPay: (r: Row) => void; className?: string }) {
  const { t } = useTranslation();
  return (
    <Button variant="outline" className={className} onClick={() => onPay(row)} aria-label={t('pay.openFor', { item: row.label })}>
      {t('pay.open')}
    </Button>
  );
}

/** The name as link to the page of the item. */
function NameLink({ row }: { row: Row }) {
  const { t } = useTranslation();
  return (
    <Link to={row.href} className={`text-primary inline-flex min-h-12 items-center underline-offset-4 hover:underline ${row.name ? '' : 'italic'}`}>
      {row.name ?? t('member.deleted')}
    </Link>
  );
}

function balanceClass(cents: number) {
  return cents > 0 ? 'text-error' : cents < 0 ? 'text-primary' : 'text-on-surface-variant';
}

function ChargeTable({ rows, onPay }: { rows: Row[]; onPay?: (r: Row) => void }) {
  const { t } = useTranslation();
  return (
    <div className="overflow-x-auto">
      <table className="text-body-medium w-full border-collapse">
        <caption className="sr-only">{t('charges.title')}</caption>
        <thead>
          <tr className="text-label-large text-on-surface-variant border-outline-variant border-b text-start">
            <th scope="col" className="p-2 text-start">
              {t('charges.col.name')}
            </th>
            <th scope="col" className="p-2 text-start">
              {t('charges.col.feeType')}
            </th>
            <th scope="col" className="p-2 text-start">
              {t('charges.col.department')}
            </th>
            <th scope="col" className="p-2 text-start">
              {t('charges.col.period')}
            </th>
            <th scope="col" className="p-2 text-end">
              {t('charges.col.charged')}
            </th>
            <th scope="col" className="p-2 text-end">
              {t('charges.col.paid')}
            </th>
            <th scope="col" className="p-2 text-end">
              {t('charges.col.balance')}
            </th>
            <th scope="col" className="p-2 text-start">
              {t('charges.col.due')}
            </th>
            {onPay && (
              <th scope="col" className="p-2 text-start">
                {t('charges.col.actions')}
              </th>
            )}
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.key} className="border-outline-variant border-b">
              <th scope="row" className="p-2 text-start font-normal">
                <NameLink row={r} />
              </th>
              <td className="p-2">{r.feeType}</td>
              <td className="p-2">{r.department}</td>
              <td className="p-2">{r.period}</td>
              <td className="p-2 text-end tabular-nums">{r.charged}</td>
              <td className="p-2 text-end tabular-nums">{r.paid}</td>
              <td className={`p-2 text-end tabular-nums ${balanceClass(r.balanceCents)}`}>{r.balance}</td>
              <td className="p-2">{r.due}</td>
              {onPay && <td className="p-2">{payable(r) && <PayButton row={r} onPay={onPay} />}</td>}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function ChargeCards({ rows, onPay }: { rows: Row[]; onPay?: (r: Row) => void }) {
  const { t } = useTranslation();
  return (
    <ul className="flex flex-col gap-2">
      {rows.map((r) => (
        <li key={r.key} className="bg-surface-container-low border-outline-variant flex flex-col gap-2 rounded-medium border p-4">
          <h2 className="text-title-medium break-words">
            <NameLink row={r} />
          </h2>
          <p className="text-body-medium text-on-surface-variant break-words">
            {t('charges.cardLine', { feeType: r.feeType, department: r.department, period: r.period })}
          </p>
          <dl className="text-body-medium grid grid-cols-2 gap-x-4 gap-y-1">
            <dt className="text-on-surface-variant">{t('charges.col.charged')}</dt>
            <dd className="text-end tabular-nums">{r.charged}</dd>
            <dt className="text-on-surface-variant">{t('charges.col.paid')}</dt>
            <dd className="text-end tabular-nums">{r.paid}</dd>
            <dt className="text-on-surface-variant">{t('charges.col.balance')}</dt>
            <dd className={`text-end tabular-nums ${balanceClass(r.balanceCents)}`}>{r.balance}</dd>
            <dt className="text-on-surface-variant">{t('charges.col.due')}</dt>
            <dd className="text-end">{r.due}</dd>
          </dl>
          {onPay && payable(r) && <PayButton row={r} onPay={onPay} className="w-full" />}
        </li>
      ))}
    </ul>
  );
}
