import { useQueryClient } from '@tanstack/react-query';
import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useLocation, useSearchParams } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Select } from '@vereinos/ui/components/select';
import { openPrintout } from '@vereinos/ui/lib/printout';
import { keys, useMandate, useMe, useMembers, usePrenotices } from '@/api/hooks';
import { ActionDialog } from '@/components/action-dialog';
import { DialogError, MandateStatusBadge, PageMessage } from '@/components/collect';
import { Field } from '@/components/field';
import { MemberList } from '@/components/member-list';
import { Modal } from '@/components/modal';
import { PageHeader } from '@/components/page';
import { Empty, ErrorView, Loading, NotFoundPage, statusOf } from '@/components/states';
import { api, ApiError } from '@/lib/api';
import { formatDay, formatTime } from '@/lib/format';
import { HOLDER_NAME_MAX, inDays, MANDATE_MEMBERS, revokeBounds, validHolderName } from '@/lib/limits';
import { nameOf } from '@/lib/members';
import { formatCents } from '@/lib/money';
import { useOnline } from '@/lib/online';
import { usePermissions } from '@/lib/rights';
import { groupIBAN, normalIBAN, validIBAN } from '@/lib/setup';
import { type Mandate, PRINT_LANGS, type PrintLang } from '@/types';

type Dialog = 'iban' | 'change' | 'payers' | 'revoke' | null;

/** /mandate?id=: one mandate with its payers and pre-notifications; with beitraege.einziehen its steps. */
export function MandatePage() {
  const [params] = useSearchParams();
  const id = params.get('id') ?? '';
  if (!id) return <NotFoundPage />;
  return <MandateView key={id} id={id} />;
}

function MandateView({ id }: { id: string }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const may = usePermissions();
  const location = useLocation();
  const qc = useQueryClient();
  const me = useMe();
  const mandate = useMandate(id);
  const prenotices = usePrenotices(id);
  const members = useMembers();
  const [dialog, setDialog] = useState<Dialog>(null);
  const [message, setMessage] = useState<{ text?: string; error?: unknown } | null>(
    (location.state as { created?: boolean } | null)?.created ? { text: t('mandates.created') } : null,
  );
  const [printLang, setPrintLang] = useState<PrintLang>(lang === 'en' ? 'en' : 'de');
  const [printing, setPrinting] = useState(false);

  const crumbs = [{ label: t('mandates.title'), to: '/mandates' }, { label: mandate.data?.reference ?? t('mandate.title') }];
  const header = <PageHeader title={mandate.data ? t('mandate.titleRef', { reference: mandate.data.reference }) : t('mandate.title')} crumbs={crumbs} help="/hilfe/beitraege-einzug#mandate" />;

  if (mandate.isError && statusOf(mandate.error) === 404) {
    return (
      <div className="flex flex-col gap-4">
        {header}
        <Empty title={t('mandate.notFound')} />
      </div>
    );
  }
  const failed = [mandate, members, me].find((q) => q.isError);
  if (failed) {
    return (
      <div className="flex flex-col gap-4">
        {header}
        <ErrorView error={failed.error} retry={() => void Promise.all([mandate.refetch(), members.refetch(), me.refetch()])} />
      </div>
    );
  }
  if (!mandate.data || !members.data || !me.data) {
    return (
      <div className="flex flex-col gap-4">
        {header}
        <Loading />
      </div>
    );
  }

  const m = mandate.data;
  const active = m.status === 'ACTIVE';
  const today = me.data.today;
  const refresh = () => Promise.all([qc.invalidateQueries({ queryKey: keys.mandates }), qc.invalidateQueries({ queryKey: keys.mandate(id) })]);
  const done = async (text: string) => {
    setDialog(null);
    setMessage({ text });
    await refresh();
  };
  /** A failed step: mandate_ended (and invalid_state) close the dialog and load the mandate anew, anything else stays in it. */
  const failedStep = (e: unknown): boolean => {
    if (e instanceof ApiError && e.code === 'mandate_ended') {
      setDialog(null);
      setMessage({ error: e });
      void refresh();
      return true;
    }
    return false;
  };
  const print = async (kind: 'form' | 'report') => {
    if (printing) return;
    setPrinting(true);
    setMessage(null);
    try {
      await openPrintout(async () => ({ blob: await (kind === 'form' ? api.mandateForm(id, printLang) : api.holderReport(id, printLang)) }));
      if (kind === 'form') void qc.invalidateQueries({ queryKey: keys.prenotices(id) });
    } catch (e) {
      setMessage({ error: e });
      if (e instanceof ApiError && e.code === 'mandate_ended') void refresh();
    } finally {
      setPrinting(false);
    }
  };
  const holderName = m.holder_member ? (nameOf(members.byId, m.holder_member) ?? t('member.deleted')) : null;

  return (
    <div className="flex flex-col gap-4">
      {header}
      {message && <PageMessage error={message.error} text={message.text} />}
      <section aria-label={t('mandate.details')} className="bg-surface-container-low border-outline-variant rounded-medium border p-4">
        <dl className="text-body-medium grid grid-cols-2 gap-x-4 gap-y-1 sm:max-w-xl">
          <dt className="text-on-surface-variant">{t('mandates.col.status')}</dt>
          <dd className="text-end">
            <MandateStatusBadge status={m.status} />
          </dd>
          <dt className="text-on-surface-variant">{t('mandates.col.holder')}</dt>
          <dd className="text-end break-words">{m.holder_name}</dd>
          <dt className="text-on-surface-variant">{t('mandate.holderMember')}</dt>
          <dd className="text-end break-words">{holderName ?? t('mandate.noMember')}</dd>
          <dt className="text-on-surface-variant">{t('mandates.col.iban')}</dt>
          <dd className="text-end font-mono">{m.iban}</dd>
          <dt className="text-on-surface-variant">{t('mandates.col.signed')}</dt>
          <dd className="text-end">{formatDay(m.signed_on, lang)}</dd>
          {m.ended_on && (
            <>
              <dt className="text-on-surface-variant">{t('mandate.endedOn')}</dt>
              <dd className="text-end">{formatDay(m.ended_on, lang)}</dd>
            </>
          )}
          {m.expires_on && (
            <>
              <dt className="text-on-surface-variant">{t('mandate.expiresOn')}</dt>
              <dd className="text-end">{formatDay(m.expires_on, lang)}</dd>
            </>
          )}
          {m.iban_changed_on && (
            <>
              <dt className="text-on-surface-variant">{t('mandate.ibanChangedOn')}</dt>
              <dd className="text-end">{formatDay(m.iban_changed_on, lang)}</dd>
            </>
          )}
        </dl>
        {m.amend_pending && <p className="text-body-medium text-on-surface-variant mt-2">{t('mandates.amendPending')}</p>}
      </section>

      {may.collect && (
        <div className="flex flex-col gap-2 sm:flex-row sm:flex-wrap">
          <Button variant="outline" className="w-full sm:w-auto" onClick={() => setDialog('iban')}>
            {t('mandate.showIban')}
          </Button>
          {active && (
            <>
              <Button variant="outline" className="w-full sm:w-auto" onClick={() => setDialog('change')}>
                {t('mandate.change')}
              </Button>
              <Button variant="outline" className="w-full sm:w-auto" onClick={() => setDialog('payers')}>
                {t('mandate.changePayers')}
              </Button>
              <Button variant="outline" className="text-error border-error hover:bg-error/8 w-full sm:w-auto" onClick={() => setDialog('revoke')}>
                {t('mandate.revoke')}
              </Button>
            </>
          )}
        </div>
      )}

      {may.collect && (
        <section aria-labelledby="mandate-print" className="flex flex-col gap-3">
          <h2 id="mandate-print" className="text-title-large">
            {t('mandate.print')}
          </h2>
          <p className="text-body-medium text-on-surface-variant">{t('mandate.printIntro')}</p>
          <Field label={t('mandate.printLang')} className="sm:max-w-xs">
            <Select value={printLang} onChange={(e) => setPrintLang(e.target.value as PrintLang)}>
              {PRINT_LANGS.map((l) => (
                <option key={l} value={l}>
                  {t(`mandate.lang.${l}`)}
                </option>
              ))}
            </Select>
          </Field>
          <div className="flex flex-col gap-2 sm:flex-row sm:flex-wrap">
            {active && (
              <Button variant="outline" className="w-full sm:w-auto" disabled={printing} onClick={() => void print('form')}>
                {t('mandate.printForm')}
              </Button>
            )}
            <Button variant="outline" className="w-full sm:w-auto" disabled={printing} onClick={() => void print('report')}>
              {t('mandate.printReport')}
            </Button>
          </div>
        </section>
      )}

      <section aria-labelledby="mandate-payers" className="flex flex-col gap-2">
        <h2 id="mandate-payers" className="text-title-large">
          {t('mandate.payers')}
        </h2>
        {m.payers.length === 0 ? (
          <p className="text-body-medium text-on-surface-variant">{t('mandate.noPayers')}</p>
        ) : (
          <ul className="text-body-medium flex flex-col gap-1">
            {m.payers.map((p) => (
              <li key={p}>{nameOf(members.byId, p) ?? t('member.deleted')}</li>
            ))}
          </ul>
        )}
      </section>

      <section aria-labelledby="mandate-prenotices" className="flex flex-col gap-2">
        <h2 id="mandate-prenotices" className="text-title-large">
          {t('mandate.prenotices')}
        </h2>
        {prenotices.isError ? (
          <ErrorView error={prenotices.error} retry={() => void prenotices.refetch()} />
        ) : !prenotices.data ? (
          <Loading />
        ) : prenotices.data.length === 0 ? (
          <p className="text-body-medium text-on-surface-variant">{t('mandate.noPrenotices')}</p>
        ) : (
          <ul className="flex flex-col gap-1">
            {prenotices.data.map((p) => (
              <li key={p.id} className="text-body-medium flex flex-wrap justify-between gap-2 sm:max-w-xl">
                <span>{t('mandate.prenoticeLine', { day: formatDay(p.due_on, lang), at: formatTime(p.created_at, lang) })}</span>
                <span className="tabular-nums">{formatCents(p.amount_cents, lang)}</span>
              </li>
            ))}
          </ul>
        )}
      </section>

      {dialog === 'iban' && <IbanDialog mandate={m} onClose={() => setDialog(null)} />}
      {dialog === 'change' && (
        <ChangeDialog mandate={m} onDone={() => void done(t('mandate.changed'))} onFailed={failedStep} onClose={() => setDialog(null)} />
      )}
      {dialog === 'payers' && (
        <PayersDialog
          mandate={m}
          onDone={(ended) => void done(t(ended ? 'mandate.endedByPayers' : 'mandate.payersChanged'))}
          onFailed={failedStep}
          onClose={() => setDialog(null)}
        />
      )}
      {dialog === 'revoke' && (
        <RevokeDialog mandate={m} today={today} onDone={() => void done(t('mandate.revoked'))} onFailed={failedStep} onClose={() => setDialog(null)} />
      )}
    </div>
  );
}

/**
 * "IBAN anzeigen": first the note that the call is logged; only the yes
 * sends POST …/iban. The IBAN then lives in the state of this dialog
 * alone, never in the query cache, and is gone when it closes.
 */
function IbanDialog({ mandate, onClose }: { mandate: Mandate; onClose: () => void }) {
  const { t } = useTranslation();
  const online = useOnline();
  const id = useId();
  const [iban, setIban] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const show = async () => {
    if (busy) return;
    setBusy(true);
    setError(null);
    try {
      setIban((await api.showIBAN(mandate.id)).iban);
    } catch (e) {
      setError(e);
    } finally {
      setBusy(false);
    }
  };
  const close = () => {
    setIban(null);
    onClose();
  };
  return (
    <Modal open labelledBy={`${id}-title`} describedBy={`${id}-text`} onClose={close}>
      <div className="flex flex-col gap-4">
        <h2 id={`${id}-title`} className="text-headline-small">
          {t('mandate.ibanTitle', { reference: mandate.reference })}
        </h2>
        {iban === null ? (
          <>
            <p id={`${id}-text`} className="text-body-medium text-on-surface-variant">
              {t('mandate.ibanLogged')}
            </p>
            <DialogError error={error} />
            <div className="flex flex-wrap justify-end gap-2">
              <Button type="button" variant="ghost" onClick={close} data-autofocus>
                {t('action.cancel')}
              </Button>
              <Button type="button" onClick={() => void show()} disabled={busy || !online}>
                {t('mandate.ibanShow')}
              </Button>
            </div>
          </>
        ) : (
          <>
            <p id={`${id}-text`} className="text-body-medium text-on-surface-variant">
              {t('mandate.ibanShown', { name: mandate.holder_name })}
            </p>
            <p className="text-title-large font-mono break-all" data-iban>
              {groupIBAN(iban)}
            </p>
            <div className="flex justify-end">
              <Button type="button" onClick={close} data-autofocus>
                {t('action.close')}
              </Button>
            </div>
          </>
        )}
      </div>
    </Modal>
  );
}

/** A step that sends once and may fail with iban_exists: the question naming that mandate, then the same once more with allow_duplicate. */
function ChangeDialog({
  mandate,
  onDone,
  onFailed,
  onClose,
}: {
  mandate: Mandate;
  onDone: () => void;
  onFailed: (e: unknown) => boolean;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const [name, setName] = useState(mandate.holder_name);
  const [iban, setIban] = useState('');
  const [errors, setErrors] = useState<{ name?: string; iban?: string; none?: string }>({});
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const [duplicate, setDuplicate] = useState<string | null>(null);

  const change = () => {
    const c: { holder_name?: string; iban?: string } = {};
    if (name.trim() !== mandate.holder_name) c.holder_name = name.trim();
    if (iban.trim() !== '') c.iban = normalIBAN(iban);
    return c;
  };
  const check = () => {
    const e: typeof errors = {};
    if (!validHolderName(name)) e.name = t('mandates.form.nameInvalid', { max: HOLDER_NAME_MAX });
    if (iban.trim() !== '' && !validIBAN(normalIBAN(iban))) e.iban = t('mandates.form.ibanInvalid');
    const c = change();
    if (Object.keys(e).length === 0 && c.holder_name === undefined && c.iban === undefined) e.none = t('mandate.changeNothing');
    setErrors(e);
    if (Object.keys(e).length > 0) return null;
    const parts = [
      c.holder_name !== undefined ? t('mandate.changeName', { from: mandate.holder_name, to: c.holder_name }) : '',
      c.iban !== undefined ? t('mandate.changeIban', { iban: `${c.iban.slice(0, 4)} •••• ${c.iban.slice(-4)}` }) : '',
    ].filter(Boolean);
    return [{ text: t('mandate.changeConfirmText', { reference: mandate.reference, changes: parts.join(' ') }), confirm: t('mandate.changeConfirm') }];
  };
  const send = async (allowDuplicate: boolean) => {
    if (busy) return;
    setBusy(true);
    setError(null);
    try {
      await api.changeMandate(mandate.id, { ...change(), ...(allowDuplicate ? { allow_duplicate: true } : {}) });
      setIban('');
      onDone();
    } catch (e) {
      setBusy(false);
      if (onFailed(e)) return;
      if (e instanceof ApiError && e.code === 'iban_exists' && !allowDuplicate) {
        setDuplicate(e.reference ?? '');
        return;
      }
      setError(e);
    }
  };
  const close = () => {
    setIban('');
    onClose();
  };

  if (duplicate !== null) {
    return (
      <ActionDialog
        title={t('mandates.duplicateTitle')}
        next={t('mandates.duplicateConfirm')}
        busy={busy}
        error={error}
        errorContext="mandate"
        check={() => [{ text: t('mandates.duplicateText', { reference: duplicate }), confirm: t('mandate.duplicateConfirm') }]}
        onSend={() => void send(true)}
        onClose={close}
      />
    );
  }
  return (
    <ActionDialog
      title={t('mandate.changeTitle', { reference: mandate.reference })}
      next={t('action.next')}
      help="/hilfe/beitraege-einzug#mandate"
      busy={busy}
      error={error}
      errorContext="mandate"
      check={check}
      onSend={() => void send(false)}
      onClose={close}
    >
      <p className="text-body-medium text-on-surface-variant">{t('mandate.changeIntro')}</p>
      <Field label={t('mandates.form.name')} hint={t('mandates.form.nameHint', { max: HOLDER_NAME_MAX })} error={errors.name}>
        <Input value={name} onChange={(e) => setName(e.target.value)} autoComplete="off" data-autofocus />
      </Field>
      <Field label={t('mandate.newIban')} hint={t('mandate.newIbanHint', { iban: mandate.iban })} error={errors.iban}>
        <Input
          value={iban}
          onChange={(e) => setIban(e.target.value)}
          onBlur={() => setIban(groupIBAN(iban))}
          autoComplete="off"
          spellCheck={false}
          autoCapitalize="characters"
          className="font-mono"
        />
      </Field>
      {errors.none && (
        <p role="alert" className="text-body-small text-error">
          {errors.none}
        </p>
      )}
    </ActionDialog>
  );
}

/** "Zahler ändern": the members the mandate pays for; none ends it, and the question says so. */
function PayersDialog({
  mandate,
  onDone,
  onFailed,
  onClose,
}: {
  mandate: Mandate;
  onDone: (ended: boolean) => void;
  onFailed: (e: unknown) => boolean;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const members = useMembers();
  const [chosen, setChosen] = useState<string[]>(mandate.payers);
  const [problem, setProblem] = useState<string | undefined>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const names = (list: string[]) => list.map((m) => nameOf(members.byId, m) ?? t('member.deleted')).join(', ');
  const check = () => {
    if (chosen.length > MANDATE_MEMBERS.max) {
      setProblem(t('mandates.form.membersInvalid', MANDATE_MEMBERS));
      return null;
    }
    setProblem(undefined);
    if (chosen.length === 0) {
      return [{ text: t('mandate.payersEndText', { reference: mandate.reference }), confirm: t('mandate.payersEnd') }];
    }
    return [{ text: t('mandate.payersConfirmText', { reference: mandate.reference, count: chosen.length, names: names(chosen) }), confirm: t('mandate.payersConfirm') }];
  };
  const send = async () => {
    setBusy(true);
    setError(null);
    try {
      await api.putMandatePayers(mandate.id, chosen);
      onDone(chosen.length === 0);
    } catch (e) {
      setBusy(false);
      if (!onFailed(e)) setError(e);
    }
  };
  return (
    <ActionDialog
      title={t('mandate.payersTitle', { reference: mandate.reference })}
      next={t('action.next')}
      tone={chosen.length === 0 ? 'destructive' : 'default'}
      busy={busy}
      error={error}
      errorContext="mandate"
      check={check}
      onSend={() => void send()}
      onClose={onClose}
    >
      <MemberList
        label={t('mandate.payers')}
        hint={t('mandate.payersHint', { max: MANDATE_MEMBERS.max })}
        members={members.data ?? []}
        byId={members.byId}
        chosen={chosen}
        error={problem}
        onAdd={(m) => !chosen.includes(m) && setChosen([...chosen, m])}
        onRemove={(m) => setChosen(chosen.filter((x) => x !== m))}
      />
    </ActionDialog>
  );
}

/** "Widerrufen": the day the account holder revoked, from the signature to today. */
function RevokeDialog({
  mandate,
  today,
  onDone,
  onFailed,
  onClose,
}: {
  mandate: Mandate;
  today: string;
  onDone: () => void;
  onFailed: (e: unknown) => boolean;
  onClose: () => void;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const bounds = revokeBounds(mandate.signed_on, today);
  const [day, setDay] = useState(today);
  const [problem, setProblem] = useState<string | undefined>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const range = { min: formatDay(bounds.min, lang), max: formatDay(bounds.max, lang) };
  const check = () => {
    if (!inDays(day, bounds)) {
      setProblem(t('form.dayRange', range));
      return null;
    }
    setProblem(undefined);
    return [{ text: t('mandate.revokeConfirmText', { reference: mandate.reference, day: formatDay(day, lang) }), confirm: t('mandate.revokeConfirm') }];
  };
  const send = async () => {
    setBusy(true);
    setError(null);
    try {
      await api.revokeMandate(mandate.id, day);
      onDone();
    } catch (e) {
      setBusy(false);
      if (!onFailed(e)) setError(e);
    }
  };
  return (
    <ActionDialog
      title={t('mandate.revokeTitle', { reference: mandate.reference })}
      next={t('action.next')}
      tone="destructive"
      busy={busy}
      error={error}
      errorContext="revoke"
      check={check}
      onSend={() => void send()}
      onClose={onClose}
    >
      <p className="text-body-medium text-on-surface-variant">{t('mandate.revokeIntro')}</p>
      <Field label={t('mandate.revokeDay')} hint={t('form.dayHint', range)} error={problem}>
        <Input type="date" value={day} min={bounds.min} max={bounds.max} onChange={(e) => setDay(e.target.value)} data-autofocus />
      </Field>
    </ActionDialog>
  );
}
