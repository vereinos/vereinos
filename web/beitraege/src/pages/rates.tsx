import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Select } from '@vereinos/ui/components/select';
import { keys, useChange, useFeeRates, useFeeTypes } from '@/api/hooks';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { Field } from '@/components/field';
import { FormDialog } from '@/components/form-dialog';
import { PageHeader } from '@/components/page';
import { ChangeError, Empty, ErrorView, Loading } from '@/components/states';
import { api } from '@/lib/api';
import { formatMonth } from '@/lib/format';
import { byDepartment } from '@/lib/lookup';
import { centsText, formatCents, parseEuro } from '@/lib/money';
import { usePermissions } from '@/lib/rights';
import { type FeeRate, type FeeRateInput, type FeeType, MAX_DUE_OFFSET, PERIOD_KINDS, type PeriodKind } from '@/types';

/** The rates of each fee type of the core, by department: the one of today and the history. */
export function RatesPage() {
  const { t, i18n } = useTranslation();
  const may = usePermissions();
  const feeTypes = useFeeTypes();
  const rates = useFeeRates();
  const [editing, setEditing] = useState<{ feeType: FeeType; rate?: FeeRate } | null>(null);
  const [deleting, setDeleting] = useState<{ feeType: FeeType; rate: FeeRate } | null>(null);
  const remove = useChange((id: string) => api.deleteFeeRate(id), [keys.feeRates, keys.feeTypes]);

  const history = useMemo(() => {
    const out = new Map<string, FeeRate[]>();
    for (const r of rates.data ?? []) out.set(r.fee_type_id, [...(out.get(r.fee_type_id) ?? []), r]);
    for (const list of out.values()) list.sort((a, b) => b.valid_from.localeCompare(a.valid_from));
    return out;
  }, [rates.data]);

  const header = <PageHeader title={t('rates.title')} subtitle={t('rates.intro')} help="/hilfe/beitraege#saetze" />;
  if (feeTypes.isError || rates.isError) {
    return (
      <div className="flex flex-col gap-4">
        {header}
        <ErrorView error={feeTypes.error ?? rates.error} retry={() => void Promise.all([feeTypes.refetch(), rates.refetch()])} />
      </div>
    );
  }
  if (feeTypes.isPending || rates.isPending) {
    return (
      <div className="flex flex-col gap-4">
        {header}
        <Loading />
      </div>
    );
  }

  const groups = byDepartment(feeTypes.data);
  const anyRate = feeTypes.data.some((f) => (history.get(f.id) ?? []).length > 0);
  const noRates = groups.length !== 0 && !anyRate;
  return (
    <div className="flex flex-col gap-6">
      {header}
      {groups.length === 0 && <Empty title={t('rates.noFeeTypes')} text={t('rates.noFeeTypesText')} />}
      {noRates && <Empty title={t('rates.empty')} text={t(may.manage ? 'rates.emptyManage' : 'rates.emptyRead')} />}
      {groups.map(({ department, feeTypes: fts }) => (
        <section key={department.id} aria-labelledby={`dep-${department.id}`} className="flex flex-col gap-3">
          <h2 id={`dep-${department.id}`} className="text-title-large">
            {department.name}
          </h2>
          <ul className="flex flex-col gap-3">
            {fts.map((ft) => (
              <FeeTypeCard
                key={ft.id}
                feeType={ft}
                rates={history.get(ft.id) ?? []}
                manage={may.manage}
                onCreate={() => setEditing({ feeType: ft })}
                onEdit={(rate) => setEditing({ feeType: ft, rate })}
                onDelete={(rate) => {
                  remove.reset();
                  setDeleting({ feeType: ft, rate });
                }}
              />
            ))}
          </ul>
        </section>
      ))}
      {editing && <RateDialog key={editing.rate?.id ?? editing.feeType.id} {...editing} onClose={() => setEditing(null)} />}
      <ConfirmDialog
        open={!!deleting}
        title={deleting ? t('rates.deleteTitle', { feeType: deleting.feeType.name }) : ''}
        text={deleting ? t('rates.deleteText', { month: formatMonth(deleting.rate.valid_from, i18n.language) }) : ''}
        confirm={t('action.delete')}
        busy={remove.isPending}
        onConfirm={() => deleting && remove.mutate(deleting.rate.id, { onSuccess: () => setDeleting(null) })}
        onCancel={() => setDeleting(null)}
      >
        <div className="mb-4">
          <ChangeError error={remove.error} />
        </div>
      </ConfirmDialog>
    </div>
  );
}

function FeeTypeCard({
  feeType,
  rates,
  manage,
  onCreate,
  onEdit,
  onDelete,
}: {
  feeType: FeeType;
  rates: FeeRate[];
  manage: boolean;
  onCreate: () => void;
  onEdit: (r: FeeRate) => void;
  onDelete: (r: FeeRate) => void;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const current = feeType.current_rate;
  const describe = (r: FeeRate) =>
    t('rates.rate', { amount: formatCents(r.amount_cents, lang), kind: t(`rates.kindName.${r.period_kind}`), days: r.due_offset_days });
  return (
    <li className="bg-surface-container-low border-outline-variant flex flex-col gap-3 rounded-medium border p-4">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="flex min-w-0 flex-col gap-1">
          <h3 className="text-title-medium break-words">{feeType.name}</h3>
          <p className="text-body-medium">{current ? t('rates.current', { rate: describe(current) }) : t('rates.noCurrent')}</p>
        </div>
        {manage && (
          <Button variant="outline" onClick={onCreate} aria-label={t('rates.createFor', { feeType: feeType.name })}>
            {t('rates.create')}
          </Button>
        )}
      </div>
      {rates.length > 0 && (
        <div className="flex flex-col gap-1">
          <h4 className="text-label-large text-on-surface-variant">{t('rates.history')}</h4>
          <ul className="flex flex-col">
            {rates.map((r) => {
              const month = formatMonth(r.valid_from, lang);
              return (
                <li key={r.id} className="border-outline-variant flex flex-wrap items-center justify-between gap-2 border-t py-1">
                  <span className="text-body-medium min-w-0 break-words">{t('rates.from', { month, rate: describe(r) })}</span>
                  {manage && (
                    <span className="flex gap-1">
                      <Button variant="ghost" onClick={() => onEdit(r)} aria-label={t('rates.editLabel', { feeType: feeType.name, month })}>
                        {t('action.edit')}
                      </Button>
                      <Button variant="ghost" onClick={() => onDelete(r)} aria-label={t('rates.deleteLabel', { feeType: feeType.name, month })}>
                        {t('action.delete')}
                      </Button>
                    </span>
                  )}
                </li>
              );
            })}
          </ul>
        </div>
      )}
    </li>
  );
}

/** The month a new rate starts: the next one. */
function nextMonth(now = new Date()): string {
  const d = new Date(now.getFullYear(), now.getMonth() + 1, 1);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`;
}

function RateDialog({ feeType, rate, onClose }: { feeType: FeeType; rate?: FeeRate; onClose: () => void }) {
  const { t, i18n } = useTranslation();
  const [amount, setAmount] = useState(rate ? centsText(rate.amount_cents, i18n.language) : '');
  const [kind, setKind] = useState<PeriodKind>(rate?.period_kind ?? feeType.current_rate?.period_kind ?? 'YEAR');
  const [month, setMonth] = useState(rate ? rate.valid_from.slice(0, 7) : nextMonth());
  const [days, setDays] = useState(String(rate?.due_offset_days ?? feeType.current_rate?.due_offset_days ?? 30));
  const [errors, setErrors] = useState<Record<string, string>>({});
  const save = useChange(
    (input: FeeRateInput) => (rate ? api.updateFeeRate(rate.id, input) : api.createFeeRate(input)),
    [keys.feeRates, keys.feeTypes],
  );

  const submit = () => {
    const cents = parseEuro(amount);
    const max = MAX_DUE_OFFSET[kind];
    const n = /^\d{1,3}$/.test(days.trim()) ? Number(days) : NaN;
    const found: Record<string, string> = {};
    if (cents === null) found.amount = t('form.amountInvalid');
    if (!/^\d{4}-(0[1-9]|1[0-2])$/.test(month)) found.month = t('form.monthInvalid');
    if (!(n >= 0 && n <= max)) found.days = t('form.daysInvalid', { max });
    setErrors(found);
    if (Object.keys(found).length > 0 || cents === null) return;
    save.mutate({ fee_type_id: feeType.id, amount_cents: cents, period_kind: kind, valid_from: `${month}-01`, due_offset_days: n }, { onSuccess: onClose });
  };

  return (
    <FormDialog
      open
      title={t(rate ? 'rates.editTitle' : 'rates.createTitle', { feeType: feeType.name })}
      submit={t('action.save')}
      busy={save.isPending}
      error={save.error}
      errorContext="rate"
      onSubmit={submit}
      onClose={onClose}
    >
      <Field label={t('rates.field.amount')} hint={t('rates.field.amountHint')} error={errors.amount}>
        <Input value={amount} onChange={(e) => setAmount(e.target.value)} inputMode="decimal" autoComplete="off" data-autofocus />
      </Field>
      <Field label={t('rates.field.kind')}>
        <Select value={kind} onChange={(e) => setKind(e.target.value as PeriodKind)}>
          {PERIOD_KINDS.map((k) => (
            <option key={k} value={k}>
              {t(`rates.kindName.${k}`)}
            </option>
          ))}
        </Select>
      </Field>
      <Field label={t('rates.field.validFrom')} hint={t('rates.field.validFromHint')} error={errors.month}>
        <Input type="month" value={month} onChange={(e) => setMonth(e.target.value)} />
      </Field>
      <Field label={t('rates.field.dueDays')} hint={t('rates.field.dueDaysHint', { max: MAX_DUE_OFFSET[kind] })} error={errors.days}>
        <Input value={days} onChange={(e) => setDays(e.target.value)} inputMode="numeric" autoComplete="off" />
      </Field>
    </FormDialog>
  );
}
