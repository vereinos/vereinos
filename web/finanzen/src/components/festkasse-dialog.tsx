import { ChevronDown, Users } from 'lucide-react';
import { useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Input } from '@vereinos/ui/components/input';
import { Select } from '@vereinos/ui/components/select';
import { keys, useChange, useMe } from '@/api/hooks';
import { api } from '@/lib/api';
import { noticeKey, useApprovalNotice } from '@/lib/approval-notice';
import { changeSources, type FestErrors, festErrors, type FestForm, festInput, suggestCode } from '@/lib/festkasse';
import { formatCents } from '@/lib/money';
import { type Account, AREAS } from '@/types';
import { Choice } from './choice';
import { Field } from './field';
import { FormDialog } from './form-dialog';
import { HelpLink } from './page';
import { focusFirstError } from './yes-no';

/**
 * "Festkasse öffnen": name, code (the first free F<n>), area (WGB), where
 * the change money comes from, its amount and the day, in one call
 * (POST /api/festkassen). The call goes out once; onDone gets the message
 * and the new account, so the page can offer to assign a sub cash box.
 * With four eyes on (GET /api/me) it says a second person must confirm
 * and asks for "Öffnen beantragen"; an approval (202, also when the switch
 * changed after the dialog opened) gives onDone the waiting message and
 * no account.
 */
export function FestkasseDialog({
  accounts,
  today,
  onClose,
  onDone,
}: {
  accounts: readonly Account[];
  today: string;
  onClose: () => void;
  onDone: (message: string, account: Account | null) => void;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const sources = changeSources(accounts);
  const [form, setForm] = useState<FestForm>(() => ({ name: '', code: suggestCode(accounts), area: 'WGB', from: sources[0]?.id ?? '', amount: '', day: today }));
  const [errors, setErrors] = useState<FestErrors>({});
  const sending = useRef(false);
  const box = useRef<HTMLDivElement>(null);
  const open = useChange((body: ReturnType<typeof festInput>) => api.openFestkasse(body), [keys.accounts, keys.entries, keys.overview, keys.counts, keys.approvals, keys.me]);
  const fourEyes = useMe().data?.four_eyes === true;
  const notice = useApprovalNotice();
  const set = <K extends keyof FestForm>(k: K, v: FestForm[K]) => {
    setForm((f) => ({ ...f, [k]: v }));
    setErrors((e) => ({ ...e, [k]: undefined }));
  };
  const err = (k: keyof FestForm) => (errors[k] ? t(errors[k]!) : undefined);

  const submit = async () => {
    if (sending.current) return;
    const found = festErrors(form, today);
    setErrors(found);
    if (Object.keys(found).length > 0) {
      focusFirstError(box.current);
      return;
    }
    const body = festInput(form);
    sending.current = true;
    try {
      const res = await open.mutateAsync(body);
      if (res.approval) {
        onDone(t('festkasse.requested', { code: body.code, notice: t(noticeKey(res.notified)) }), null);
        return;
      }
      const into = res.entries.find((e) => e.account_id === res.account.id);
      onDone(
        into
          ? t('festkasse.openedWithChange', { code: res.account.code, amount: formatCents(body.amount_cents, lang), docNo: into.doc_no })
          : t('festkasse.opened', { code: res.account.code }),
        res.account,
      );
    } catch {
      // The dialog shows open.error and stays open.
    } finally {
      sending.current = false;
    }
  };

  return (
    <FormDialog
      open
      title={t('festkasse.title')}
      submit={t(fourEyes ? 'festkasse.request' : 'festkasse.submit')}
      busy={open.isPending}
      error={open.error}
      errorContext="festkasse"
      hold
      onSubmit={() => void submit()}
      onClose={onClose}
    >
      <div ref={box} className="flex flex-col gap-4">
        <p className="text-body-medium text-on-surface-variant">{t('festkasse.intro')}</p>
        {fourEyes && (
          <Alert>
            <Users aria-hidden="true" />
            <AlertDescription>{t('festkasse.fourEyes', { notice })}</AlertDescription>
          </Alert>
        )}
        <HelpLink href="/hilfe/finanzen-festkasse#schritte" label={t('festkasse.help')} className="-ms-3 -mt-2 self-start" />
        <Field label={t('festkasse.name')} hint={t('festkasse.nameHint')} error={err('name')}>
          <Input value={form.name} maxLength={60} autoComplete="off" onChange={(e) => set('name', e.target.value)} />
        </Field>
        <Field label={t('accounts.form.code')} hint={t('festkasse.codeHint')} error={err('code')}>
          <Input
            value={form.code}
            maxLength={5}
            autoComplete="off"
            autoCapitalize="characters"
            spellCheck={false}
            className="max-w-32"
            onChange={(e) => set('code', e.target.value.toUpperCase())}
          />
        </Field>
        <details className="group border-outline-variant rounded-medium border">
          <summary className="text-label-large flex min-h-12 cursor-pointer items-center justify-between gap-2 px-3 focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-ring">
            <span>{t('festkasse.more', { area: t(`area.name.${form.area}`) })}</span>
            <ChevronDown aria-hidden="true" className="text-on-surface-variant size-5 shrink-0 transition-transform group-open:rotate-180 motion-reduce:transition-none" />
          </summary>
          <div className="px-3 pb-3">
            <Choice
              legend={t('festkasse.area')}
              hideLegend
              hint={t('festkasse.areaHint')}
              options={AREAS.map((a) => ({ value: a, label: t(`area.name.${a}`) }))}
              value={form.area}
              onChange={(a) => set('area', a)}
            />
          </div>
        </details>
        <Field label={t('festkasse.from')} hint={t('festkasse.fromHint')} error={err('from')}>
          <Select value={form.from} onChange={(e) => set('from', e.target.value)}>
            <option value="">{t('festkasse.fromChoose')}</option>
            {sources.map((a) => (
              <option key={a.id} value={a.id}>
                {t('ledger.accountChip', { code: a.code, name: a.name })}
              </option>
            ))}
          </Select>
        </Field>
        <Field label={t('festkasse.amount')} hint={t('festkasse.amountHint')} error={err('amount')}>
          <Input value={form.amount} inputMode="decimal" autoComplete="off" className="max-w-40" onChange={(e) => set('amount', e.target.value)} />
        </Field>
        <Field label={t('festkasse.day')} hint={t('festkasse.dayHint')} error={err('day')} className="max-w-60">
          <Input type="date" max={today} value={form.day} onChange={(e) => set('day', e.target.value)} />
        </Field>
      </div>
    </FormDialog>
  );
}
