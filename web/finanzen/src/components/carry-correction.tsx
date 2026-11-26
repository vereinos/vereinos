import { useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { cn } from '@vereinos/ui/lib/utils';
import { AreaChip } from '@/components/area-chip';
import { Field } from '@/components/field';
import { FormDialog } from '@/components/form-dialog';
import { HelpLink } from '@/components/page';
import { formatCents, formatSigned } from '@/lib/money';
import { useReturnFocus } from '@/lib/return-focus';
import type { Area, Category, ClosingCarry } from '@/types';

/** The help on the carry correction. */
export const CARRY_HELP = '/hilfe/finanzen-abschluss#uebertragskorrektur';
/** The longest reason of a carry correction (store.MaxEntryText). */
export const MAX_CARRY_REASON = 140;
/** The key of the category a carry correction books on (store.CategoryCashDifference). */
export const CASH_DIFFERENCE = 'cash_difference';

/** A carry correction noted for the closing; it lives in the page only, the closing books it. */
export interface NotedCorrection {
  area: Area;
  reason: string;
}

/** The reason as the server counts it: trimmed, in characters; the i18n key of what is wrong, or null. */
export function carryReasonError(reason: string): string | null {
  const n = [...reason.trim()].length;
  if (n === 0) return 'closing.carry.reasonMissing';
  if (n > MAX_CARRY_REASON) return 'closing.carry.reasonLong';
  return null;
}

/**
 * Whether the conflicts of carry no longer stop the closing: there is at
 * least one, each is correctable and noted. carry_possible stays red in the
 * checklist all the same; the server decides.
 */
export function carryCovered(carry: readonly ClosingCarry[], noted: Readonly<Record<string, NotedCorrection>>): boolean {
  const conflicts = carry.filter((k) => k.conflict);
  return conflicts.length > 0 && conflicts.every((k) => k.correctable && noted[k.account_id] !== undefined);
}

/**
 * The carry corrections of an open year (F4a-iii): for each account in
 * conflict its opening balance now, the carry and the difference, and
 * with finanzen.abschliessen "Übertragskorrektur vormerken…". A conflict
 * that cannot be corrected keeps its plain note. Nothing is booked here.
 */
export function CarryCorrections({
  year,
  carry,
  categories,
  noted,
  mayClose,
  name,
  onNote,
}: {
  year: number;
  carry: readonly ClosingCarry[];
  categories: readonly Category[] | undefined;
  noted: Readonly<Record<string, NotedCorrection>>;
  mayClose: boolean;
  name: (id: string) => string;
  onNote: (account: string, c: NotedCorrection | null) => void;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const focus = useReturnFocus();
  const heading = useRef<HTMLHeadingElement>(null);
  const [editing, setEditing] = useState<ClosingCarry | null>(null);
  const conflicts = carry.filter((k) => k.conflict);
  if (conflicts.length === 0) return null;
  const next = year + 1;
  const category = categories?.find((c) => c.key === CASH_DIFFERENCE);
  const missing = categories !== undefined && category === undefined;
  const values = { year, next };

  const open = (k: ClosingCarry, from: HTMLElement) => {
    focus.remember(from);
    setEditing(k);
  };
  const close = () => {
    setEditing(null);
    focus.restore(() => heading.current);
  };

  return (
    <section aria-labelledby="closing-carry" className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id="closing-carry" ref={heading} tabIndex={-1} className="text-title-large outline-none">
          {t('closing.carry.title')}
        </h2>
        <HelpLink href={CARRY_HELP} label={t('closing.carry.help')} />
      </div>
      <p className="text-body-medium text-on-surface-variant">{t('closing.carry.text', values)}</p>
      {missing && conflicts.some((k) => k.correctable) && (
        <Alert role="status">
          <AlertDescription>{t('closing.carry.categoryMissing')}</AlertDescription>
        </Alert>
      )}
      <ul className="grid gap-3 md:grid-cols-2">
        {conflicts.map((k) => {
          const n = noted[k.account_id];
          const diff = k.difference_cents ?? (k.current_cents ?? 0) - k.carried_cents;
          return (
            <li
              key={k.account_id}
              data-carry={k.account_id}
              className={cn('bg-surface-container-low border-outline-variant flex flex-col gap-2 rounded-medium border border-s-8 p-4', n ? 'border-s-primary' : 'border-s-error')}
            >
              <h3 className="text-title-medium break-words">{name(k.account_id)}</h3>
              <dl className="text-body-medium flex flex-col gap-1">
                <Row label={t('closing.carry.current', values)} value={k.current_cents === null ? t('closing.preview.unset') : formatSigned(k.current_cents, lang)} />
                <Row label={t('closing.carry.carried', values)} value={formatSigned(k.carried_cents, lang)} />
                <Row label={t('closing.carry.difference')} value={formatSigned(diff, lang)} strong />
              </dl>
              {!k.correctable ? (
                <p className="text-body-medium">{t('closing.carry.notCorrectable', values)}</p>
              ) : (
                <>
                  <p className="text-body-medium">{t(diff > 0 ? 'closing.carry.directionIn' : 'closing.carry.directionOut', { ...values, amount: formatCents(Math.abs(diff), lang) })}</p>
                  {n ? (
                    <div className="flex flex-col gap-1">
                      <p className="text-body-medium">
                        {t('closing.carry.noted', { area: t(`area.name.${n.area}`) })}
                      </p>
                      <p className="text-body-medium text-on-surface-variant break-words">{t('closing.carry.notedReason', { reason: n.reason })}</p>
                    </div>
                  ) : (
                    <p className="text-body-medium text-error">{t('closing.carry.open')}</p>
                  )}
                  {mayClose && (
                    <div className="flex flex-wrap gap-2">
                      <Button variant={n ? 'outline' : 'default'} disabled={missing} onClick={(e) => open(k, e.currentTarget)}>
                        {t(n ? 'closing.carry.change' : 'closing.carry.note')}
                      </Button>
                      {n && (
                        <Button variant="ghost" onClick={() => onNote(k.account_id, null)}>
                          {t('closing.carry.remove')}
                        </Button>
                      )}
                    </div>
                  )}
                </>
              )}
            </li>
          );
        })}
      </ul>
      {editing && (
        <CarryDialog
          year={year}
          carry={editing}
          name={name(editing.account_id)}
          initial={noted[editing.account_id] ?? null}
          defaultArea={category?.default_area ?? 'IDEELL'}
          onCancel={close}
          onSave={(c) => {
            onNote(editing.account_id, c);
            close();
          }}
        />
      )}
    </section>
  );
}

function Row({ label, value, strong }: { label: string; value: string; strong?: boolean }) {
  return (
    <div className={cn('flex flex-wrap justify-between gap-x-3', strong && 'text-title-small')}>
      <dt className={strong ? undefined : 'text-on-surface-variant'}>{label}</dt>
      <dd className="ms-auto text-end whitespace-nowrap tabular-nums">{value}</dd>
    </div>
  );
}

/** The dialog of one carry correction: the facts, area, reason and the confirmation. */
function CarryDialog({
  year,
  carry: k,
  name,
  initial,
  defaultArea,
  onCancel,
  onSave,
}: {
  year: number;
  carry: ClosingCarry;
  name: string;
  initial: NotedCorrection | null;
  defaultArea: Area;
  onCancel: () => void;
  onSave: (c: NotedCorrection) => void;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const id = useId();
  const next = year + 1;
  const diff = k.difference_cents ?? (k.current_cents ?? 0) - k.carried_cents;
  const amount = formatCents(Math.abs(diff), lang);
  const [area, setArea] = useState<Area>(initial?.area ?? defaultArea);
  const [reason, setReason] = useState(initial?.reason ?? '');
  const [reasonErr, setReasonErr] = useState<string | null>(null);
  const [checked, setChecked] = useState(initial !== null);
  const [missingCheck, setMissingCheck] = useState(false);
  const n = [...reason.trim()].length;

  const save = () => {
    const err = carryReasonError(reason);
    setReasonErr(err);
    setMissingCheck(!checked);
    if (err || !checked) return;
    onSave({ area, reason: reason.trim() });
  };

  return (
    <FormDialog open title={t('closing.carry.dialogTitle', { account: name })} submit={t('closing.carry.save')} busy={false} error={null} onSubmit={save} onClose={onCancel}>
      <p className="text-body-medium text-on-surface-variant">{t('closing.carry.dialogText', { year, next })}</p>
      <dl className="text-body-medium flex flex-col gap-1">
        <Row label={t('closing.carry.account')} value={name} />
        <Row label={t('closing.carry.current', { next })} value={k.current_cents === null ? t('closing.preview.unset') : formatSigned(k.current_cents, lang)} />
        <Row label={t('closing.carry.carried', { year })} value={formatSigned(k.carried_cents, lang)} />
        <Row label={t('closing.carry.difference')} value={formatSigned(diff, lang)} strong />
      </dl>
      <p className="text-body-medium">{t(diff > 0 ? 'closing.carry.directionIn' : 'closing.carry.directionOut', { next, amount })}</p>
      <AreaChip value={area} onChange={setArea} />
      <p className="text-body-small text-on-surface-variant">{t('closing.carry.areaHint')}</p>
      <Field label={t('closing.carry.reason')} hint={t('closing.carry.reasonHint')} error={reasonErr ? t(reasonErr, { max: MAX_CARRY_REASON }) : undefined}>
        <Input
          autoComplete="off"
          enterKeyHint="done"
          value={reason}
          onChange={(e) => {
            setReason(e.target.value);
            setReasonErr(null);
          }}
        />
      </Field>
      <p aria-live="polite" className={cn('text-body-small text-end tabular-nums', n > MAX_CARRY_REASON ? 'text-error' : 'text-on-surface-variant')}>
        {t('closing.reopen.counter', { n, max: MAX_CARRY_REASON })}
      </p>
      <div className="flex flex-col gap-1">
        <label className="text-body-large flex min-h-12 items-start gap-3">
          <input
            type="checkbox"
            className="accent-primary mt-1 size-5 shrink-0"
            checked={checked}
            aria-invalid={missingCheck ? true : undefined}
            aria-describedby={missingCheck ? `${id}-check-error` : undefined}
            onChange={(e) => {
              setChecked(e.target.checked);
              setMissingCheck(false);
            }}
          />
          <span>{t('closing.carry.confirm', { amount, next })}</span>
        </label>
        {missingCheck && (
          <p id={`${id}-check-error`} className="text-body-small text-error">
            {t('closing.carry.confirmMissing')}
          </p>
        )}
      </div>
      <p className="text-body-small text-on-surface-variant">{t('closing.carry.later')}</p>
      <HelpLink href={CARRY_HELP} label={t('closing.carry.help')} className="-ms-3 self-start" />
    </FormDialog>
  );
}
