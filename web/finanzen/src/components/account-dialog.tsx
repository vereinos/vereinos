import { useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Select } from '@vereinos/ui/components/select';
import { keys, useChange, useMe, useOverview, useYears } from '@/api/hooks';
import { api } from '@/lib/api';
import { noticeKey, useApprovalNotice } from '@/lib/approval-notice';
import { formatCents } from '@/lib/money';
import { CODE, IBAN_LAST4, validName } from '@/lib/setup';
import {
  type Account,
  type AccountInput,
  type AccountKind,
  type AccountPatch,
  type AccountRequested,
  ACCOUNT_KINDS,
  type Area,
  AREAS,
  CASH_MODES,
  type CashMode,
  isArea,
  isRequested,
} from '@/types';
import { Choice } from './choice';
import { ConfirmDialog } from './confirm-dialog';
import { Field } from './field';
import { FormDialog } from './form-dialog';
import { FourEyesHint } from './four-eyes-hint';
import { ReadOnly } from './read-only';
import { ChangeError } from './states';
import { HelpLink } from './page';
import { focusFirstError } from './yes-no';

interface Draft {
  code: string;
  name: string;
  kind: AccountKind | '';
  cashMode: CashMode | '';
  iban: string;
  area: Area | '';
}

type Errors = Partial<Record<keyof Draft, string>>;

function draftOf(a: Account | undefined): Draft {
  if (!a) return { code: '', name: '', kind: '', cashMode: '', iban: '', area: 'IDEELL' };
  return { code: a.code, name: a.name, kind: a.kind, cashMode: a.cash_mode ?? '', iban: a.iban_last4 ?? '', area: a.default_area ?? '' };
}

/** The problems of the form as i18n keys; code and kind only when the account is new. */
export function accountErrors(d: Draft, isNew: boolean): Errors {
  const e: Errors = {};
  if (isNew && !CODE.test(d.code)) e.code = 'accounts.form.codeInvalid';
  if (!validName(d.name)) e.name = 'accounts.form.nameInvalid';
  if (isNew && !d.kind) e.kind = 'accounts.form.kindMissing';
  if (d.kind === 'CASH' && !d.cashMode) e.cashMode = 'accounts.form.cashModeMissing';
  if (d.kind === 'BANK' && d.iban !== '' && !IBAN_LAST4.test(d.iban)) e.iban = 'accounts.form.ibanInvalid';
  return e;
}

/** The body of POST /api/accounts: a cash mode only for a cash box, the IBAN digits only for a bank account. */
export function accountInput(d: Draft & { kind: AccountKind }): AccountInput {
  return {
    code: d.code,
    name: d.name.trim(),
    kind: d.kind,
    cash_mode: d.kind === 'CASH' && d.cashMode ? d.cashMode : null,
    default_area: isArea(d.area) ? d.area : null,
    iban_last4: d.kind === 'BANK' && d.iban !== '' ? d.iban : null,
  };
}

/** The body of PATCH /api/accounts/{id}: only what differs from a; code and kind never. */
export function accountPatch(a: Account, d: Draft): AccountPatch {
  const p: AccountPatch = {};
  const name = d.name.trim();
  if (name !== a.name) p.name = name;
  const area = isArea(d.area) ? d.area : null;
  if (area !== a.default_area) p.default_area = area;
  if (a.kind === 'CASH' && d.cashMode && d.cashMode !== a.cash_mode) p.cash_mode = d.cashMode;
  const iban = d.iban === '' ? null : d.iban;
  if (a.kind === 'BANK' && iban !== a.iban_last4) p.iban_last4 = iban;
  return p;
}

/** The balance of an account at the end of the latest fiscal year (as the server's check value of a deactivation); null until loaded. */
function useLatestBalance(account: Account | undefined, enabled: boolean): { year: number; cents: number } | null {
  const years = useYears();
  const list = years.data ?? [];
  const latest = enabled && list.length > 0 ? Math.max(...list.map((y) => y.year)) : null;
  const overview = useOverview(latest);
  const b = overview.data?.accounts.find((a) => a.id === account?.id);
  return latest !== null && overview.data ? { year: latest, cents: b?.closing_cents ?? 0 } : null;
}

/**
 * Creates an account (without account) or changes one: code and kind
 * only when new; a cash box needs its mode, a bank account may have the
 * last four digits of its IBAN; the area is a suggestion. "Deaktivieren"
 * or "Wieder aktivieren" ask first. Each call goes out once; onDone gets
 * the message and whether it waits for a second person, onClose ends
 * without a change. With four eyes on (GET /api/me, F4d-vi) a new
 * account, another cash mode, a deactivation and a reactivation are
 * requests: the dialog says so at its start, its buttons say
 * "… beantragen", and an answer 202 (also when the switch went on after
 * the dialog opened) gives the waiting message. Name, area and IBAN
 * digits go out first and at once, the cash mode after them as a request
 * of its own (decision 6); when only the request fails, the dialog says
 * the free fields are saved and goes on from the saved account. The
 * question before a deactivation shows the balance of the latest year
 * and, for a cash box with money, advises "Kasse schließen".
 */
export function AccountDialog({ account, onClose, onDone }: { account?: Account; onClose: () => void; onDone: (message: string, waiting?: boolean) => void }) {
  const { t, i18n } = useTranslation();
  const fourEyes = useMe().data?.four_eyes === true;
  const notice = useApprovalNotice();
  const isNew = !account;
  const [draft, setDraft] = useState<Draft>(() => draftOf(account));
  const [errors, setErrors] = useState<Errors>({});
  const [asking, setAsking] = useState(false);
  // The account as saved by the first step of a request of the cash mode whose second step failed.
  const [saved, setSaved] = useState<Account | undefined>(undefined);
  const base = saved ?? account;
  const sent = useRef(false);
  const box = useRef<HTMLDivElement>(null);
  const create = useChange((body: AccountInput) => api.createAccount(body), [keys.accounts, keys.approvals]);
  const patch = useChange((p: AccountPatch) => api.patchAccount(account!.id, p), [keys.accounts, keys.approvals]);
  const change = isNew ? create : patch;
  const balance = useLatestBalance(account, fourEyes && !!account?.active && asking);
  const requested = (field: 'CREATE' | 'ACTIVE' | 'REACTIVATE' | 'CASH_MODE', res: AccountRequested, code: string) =>
    t(`accountChange.requested.${field}`, { code, notice: t(noticeKey(res.notified)) });
  const set = <K extends keyof Draft>(k: K, v: Draft[K]) => {
    setDraft((d) => ({ ...d, [k]: v }));
    setErrors((e) => ({ ...e, [k]: undefined }));
  };
  const err = (k: keyof Draft) => (errors[k] ? t(errors[k]!) : undefined);
  const once = (run: (done: () => void) => void) => {
    if (sent.current) return;
    sent.current = true;
    run(() => (sent.current = false));
  };

  const submit = () => {
    const e = accountErrors(draft, isNew);
    setErrors(e);
    if (Object.keys(e).length > 0) {
      focusFirstError(box.current);
      return;
    }
    if (isNew) {
      const body = accountInput({ ...draft, kind: draft.kind as AccountKind });
      once((reset) =>
        create.mutate(body, {
          onSuccess: (res) => (isRequested(res) ? onDone(requested('CREATE', res, body.code), true) : onDone(t('accounts.created', { code: body.code }))),
          onError: reset,
        }),
      );
      return;
    }
    const p = accountPatch(base!, draft);
    if (Object.keys(p).length === 0) {
      onClose();
      return;
    }
    const { cash_mode, ...free } = p;
    if (!fourEyes || cash_mode === undefined) {
      once((reset) =>
        patch.mutate(p, {
          onSuccess: (res) => (isRequested(res) ? onDone(requested('CASH_MODE', res, account.code), true) : onDone(t('accounts.saved', { code: account.code }))),
          onError: reset,
        }),
      );
      return;
    }
    // Four eyes: a patch that changes the cash mode may change nothing else, so the free fields go first.
    once((reset) => {
      void (async () => {
        const freed = Object.keys(free).length > 0;
        if (freed) {
          try {
            const first = await patch.mutateAsync(free);
            if (!isRequested(first)) setSaved(first);
          } catch {
            reset();
            return;
          }
        }
        try {
          const res = await patch.mutateAsync({ cash_mode });
          if (!isRequested(res)) {
            onDone(t('accounts.saved', { code: account.code }));
            return;
          }
          const text = requested('CASH_MODE', res, account.code);
          onDone(freed || saved ? t('accountChange.savedAndRequested', { code: account.code, requested: text }) : text, true);
        } catch {
          reset();
        }
      })();
    });
  };
  const toggle = () => {
    if (!account) return;
    const active = !account.active;
    once((reset) =>
      patch.mutate(
        { active },
        {
          onSuccess: (res) =>
            isRequested(res)
              ? onDone(requested(active ? 'REACTIVATE' : 'ACTIVE', res, account.code), true)
              : onDone(t(active ? 'accounts.reactivated' : 'accounts.deactivated', { code: account.code })),
          onError: reset,
        },
      ),
    );
  };

  if (account && asking) {
    const verb = account.active ? 'deactivate' : 'reactivate';
    // A request loses nothing yet: not in the colour of a destructive action.
    const request = fourEyes;
    return (
      <ConfirmDialog
        open
        title={request ? t(`accountChange.${verb}Title`, { code: account.code }) : t(`accounts.${verb}Title`, { code: account.code })}
        lead={request && <FourEyesHint text={t(`accountChange.hint.${verb}`, { notice })} />}
        text={t(request && account.active ? 'accounts.deactivateTextFourEyes' : `accounts.${verb}Text`)}
        confirm={request ? t(`accountChange.request.${verb}`) : t(account.active ? 'action.deactivate' : 'action.reactivate')}
        tone={account.active && !request ? 'destructive' : 'default'}
        busy={patch.isPending}
        hold
        onCancel={onClose}
        onConfirm={toggle}
      >
        {request && account.active && balance && (
          <div className="text-body-medium mb-6 flex flex-col gap-2">
            <p className="tabular-nums">{t('accountChange.balance', { year: balance.year, amount: formatCents(balance.cents, i18n.language) })}</p>
            {account.kind === 'CASH' && balance.cents !== 0 && <p>{t('accountChange.closeAdvice')}</p>}
          </div>
        )}
        {patch.error !== null && (
          <div className="mb-4">
            <ChangeError error={patch.error} context="account" />
          </div>
        )}
      </ConfirmDialog>
    );
  }
  const cashModeRequest = fourEyes && !!base && draft.cashMode !== '' && draft.cashMode !== base.cash_mode;
  const freeChange = !!base && Object.keys(accountPatch(base, draft)).some((k) => k !== 'cash_mode');
  const submitLabel = isNew
    ? t(fourEyes ? 'accountChange.request.create' : 'accounts.form.create')
    : cashModeRequest
      ? t(freeChange ? 'accountChange.request.saveAndRequest' : 'accountChange.request.cashMode')
      : t('action.save');
  const kindOptions = ACCOUNT_KINDS.map((k) => ({ value: k, label: t(`accounts.kind.${k}`) }));
  return (
    <FormDialog
      open
      title={isNew ? t('accounts.form.createTitle') : t('accounts.form.editTitle', { code: account.code })}
      submit={submitLabel}
      busy={change.isPending}
      error={change.error}
      errorContext="account"
      hold
      onSubmit={submit}
      onClose={onClose}
      extra={
        account && (
          <Button
            type="button"
            variant="outline"
            disabled={change.isPending}
            onClick={() => {
              patch.reset();
              setAsking(true);
            }}
          >
            {t(account.active ? 'action.deactivate' : 'action.reactivate')}
          </Button>
        )
      }
    >
      <div ref={box} className="flex flex-col gap-4">
        {saved && change.error !== null && (
          <p role="status" className="text-body-medium" data-saved-not-requested="">
            {t('accountChange.savedNotRequested', { code: saved.code })}
          </p>
        )}
        {fourEyes && (isNew ? <FourEyesHint text={t('accountChange.hint.create', { notice })} /> : account.kind === 'CASH' && <FourEyesHint text={t('accountChange.hint.edit')} />)}
        {isNew ? (
          <Field label={t('accounts.form.code')} hint={t('accounts.form.codeHint')} error={err('code')}>
            <Input
              value={draft.code}
              maxLength={5}
              autoComplete="off"
              autoCapitalize="characters"
              spellCheck={false}
              onChange={(e) => set('code', e.target.value.toUpperCase())}
            />
          </Field>
        ) : (
          <ReadOnly label={t('accounts.form.code')} value={account.code} hint={t('accounts.form.fixed')} />
        )}
        <Field label={t('accounts.form.name')} hint={t('accounts.form.nameHint')} error={err('name')}>
          <Input value={draft.name} maxLength={60} autoComplete="off" onChange={(e) => set('name', e.target.value)} />
        </Field>
        {isNew ? (
          <Choice legend={t('accounts.form.kind')} options={kindOptions} value={draft.kind} onChange={(k) => set('kind', k)} error={err('kind')} inline />
        ) : (
          <ReadOnly label={t('accounts.form.kind')} value={t(`accounts.kind.${account.kind}`)} hint={t('accounts.form.fixed')} />
        )}
        {draft.kind === 'CASH' && (
          <Choice
            legend={t('accounts.form.cashMode')}
            options={CASH_MODES.map((m) => ({ value: m, label: t(`accounts.cashMode.${m}`), hint: t(`accounts.cashModeHint.${m}`) }))}
            value={draft.cashMode}
            onChange={(m) => set('cashMode', m)}
            error={err('cashMode')}
          />
        )}
        {draft.kind === 'BANK' && (
          <Field label={t('accounts.form.iban')} hint={t('accounts.form.ibanHint')} error={err('iban')}>
            <Input
              value={draft.iban}
              inputMode="numeric"
              maxLength={4}
              autoComplete="off"
              className="max-w-32"
              onChange={(e) => set('iban', e.target.value.trim())}
            />
          </Field>
        )}
        <Field label={t('accounts.form.area')} hint={t('accounts.form.areaHint')}>
          <Select value={draft.area} onChange={(e) => set('area', isArea(e.target.value) ? e.target.value : '')}>
            <option value="">{t('accounts.noArea')}</option>
            {AREAS.map((a) => (
              <option key={a} value={a}>
                {t(`area.name.${a}`)}
              </option>
            ))}
          </Select>
        </Field>
        <HelpLink href="/hilfe/finanzen#bereich" label={t('area.help')} className="-ms-3 -mt-2 self-start" />
      </div>
    </FormDialog>
  );
}
