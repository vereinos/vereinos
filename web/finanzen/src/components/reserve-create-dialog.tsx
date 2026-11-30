import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Input } from '@vereinos/ui/components/input';
import { Textarea } from '@vereinos/ui/components/textarea';
import { RESERVES_HELP } from '@/lib/help';
import { checkReserve, FIRST_PLANNED_YEAR, LAST_PLANNED_YEAR, MAX_NAME, MAX_PURPOSE, type ReserveErrors, type ReserveForm } from '@/lib/reserves';
import { RESERVE_KINDS, type ReserveInput } from '@/types';
import { Choice } from './choice';
import { Field } from './field';
import { FormDialog } from './form-dialog';
import { HelpLink } from './page';

/** "Rücklage anlegen": kind with its short explanation, name, purpose and an optional planned year; checked before it is sent. */
export function ReserveCreateDialog({
  busy,
  error,
  onClose,
  onCreate,
}: {
  busy: boolean;
  error: unknown;
  onClose: () => void;
  onCreate: (input: ReserveInput) => void;
}) {
  const { t } = useTranslation();
  const [form, setForm] = useState<ReserveForm>({ kind: '', name: '', purpose: '', planned: '' });
  const [errors, setErrors] = useState<ReserveErrors>({});
  const set = (patch: Partial<ReserveForm>) => {
    setForm((f) => ({ ...f, ...patch }));
    setErrors((e) => {
      const next = { ...e };
      for (const k of Object.keys(patch) as (keyof ReserveForm)[]) delete next[k];
      return next;
    });
  };
  const submit = () => {
    const checked = checkReserve(form);
    if ('errors' in checked) {
      setErrors(checked.errors);
      return;
    }
    onCreate(checked.input);
  };
  const values = { max: 0, min: FIRST_PLANNED_YEAR, last: LAST_PLANNED_YEAR };
  const err = (k: keyof ReserveForm, max = 0) => (errors[k] ? t(errors[k]!, { ...values, max }) : undefined);
  return (
    <FormDialog open title={t('reserves.create.title')} submit={t('reserves.create.submit')} busy={busy} error={error} errorContext="reserve" hold onSubmit={submit} onClose={onClose}>
      <HelpLink href={`${RESERVES_HELP}#anlegen`} label={t('reserves.create.help')} className="-ms-3 self-start" />
      <Choice
        legend={t('reserves.create.kind')}
        value={form.kind}
        onChange={(kind) => set({ kind })}
        options={RESERVE_KINDS.map((k) => ({ value: k, label: t(`reserves.kind.${k}`), hint: t(`reserves.kindHint.${k}`) }))}
        error={err('kind')}
      />
      <Field label={t('reserves.create.name')} hint={t('reserves.create.nameHint', { max: MAX_NAME })} error={err('name', MAX_NAME)}>
        <Input autoComplete="off" value={form.name} onChange={(e) => set({ name: e.target.value })} />
      </Field>
      <Field label={t('reserves.create.purpose')} hint={t('reserves.create.purposeHint', { max: MAX_PURPOSE })} error={err('purpose', MAX_PURPOSE)}>
        <Textarea rows={3} autoComplete="off" value={form.purpose} onChange={(e) => set({ purpose: e.target.value })} />
      </Field>
      <Field label={t('reserves.create.planned')} hint={t('reserves.create.plannedHint', values)} error={err('planned')}>
        <Input className="w-full max-w-40" inputMode="numeric" autoComplete="off" value={form.planned} onChange={(e) => set({ planned: e.target.value })} />
      </Field>
    </FormDialog>
  );
}
