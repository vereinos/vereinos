import { useQueryClient } from '@tanstack/react-query';
import { useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate, useSearchParams } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { Input } from '@vereinos/ui/components/input';
import { Select } from '@vereinos/ui/components/select';
import { keys, useMandates, useMe, useMembers } from '@/api/hooks';
import { DialogError, MandateStatusBadge, SetupNotice } from '@/components/collect';
import { Field } from '@/components/field';
import { MemberPicker } from '@/components/member-picker';
import { MemberList } from '@/components/member-list';
import { Modal } from '@/components/modal';
import { PageHeader } from '@/components/page';
import { Empty, ErrorView, Loading } from '@/components/states';
import { api, ApiError } from '@/lib/api';
import { formatDay } from '@/lib/format';
import { HOLDER_NAME_MAX, inDays, MANDATE_MEMBERS, signedOnBounds, validHolderName } from '@/lib/limits';
import { fullName } from '@/lib/members';
import { useOnline } from '@/lib/online';
import { usePermissions } from '@/lib/rights';
import { groupIBAN, normalIBAN, validIBAN } from '@/lib/setup';
import { useWide } from '@/lib/wide';
import type { Mandate, NewMandate } from '@/types';

/** The last day of a mandate as the list shows it: its end, or while active the day it expires without a collection. */
function endText(m: Mandate, t: (k: string, v?: Record<string, unknown>) => string, lang: string): string {
  if (m.ended_on) return t('mandates.endedOn', { day: formatDay(m.ended_on, lang) });
  if (m.expires_on) return t('mandates.expiresOn', { day: formatDay(m.expires_on, lang) });
  return '';
}

/** The mandates: by default the active ones, as cards or (from 840 px) a table; "Mandat anlegen" with beitraege.einziehen. */
export function MandatesPage() {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const may = usePermissions();
  const wide = useWide();
  const [params, setParams] = useSearchParams();
  const all = params.get('status') === 'all';
  const mandates = useMandates();
  const [creating, setCreating] = useState(false);

  const header = (
    <PageHeader
      title={t('mandates.title')}
      subtitle={t('mandates.intro')}
      help="/hilfe/beitraege-einzug#mandate"
      actions={may.collect && <Button onClick={() => setCreating(true)}>{t('mandates.create')}</Button>}
    />
  );

  let body;
  if (mandates.isError) body = <ErrorView error={mandates.error} retry={() => void mandates.refetch()} />;
  else if (!mandates.data) body = <Loading />;
  else {
    const shown = mandates.data.filter((m) => all || m.status === 'ACTIVE');
    body =
      shown.length === 0 ? (
        <Empty title={t(all ? 'mandates.empty' : 'mandates.emptyActive')} text={t(may.collect ? 'mandates.emptyCollect' : 'mandates.emptyRead')} />
      ) : (
        <>
          <p role="status" className="text-body-medium text-on-surface-variant">
            {t('mandates.count', { count: shown.length })}
          </p>
          {wide ? <MandateTable mandates={shown} lang={lang} /> : <MandateCards mandates={shown} lang={lang} />}
        </>
      );
  }

  return (
    <div className="flex flex-col gap-4">
      {header}
      {may.collect && <SetupNotice need="prefix" />}
      <Field label={t('mandates.filter')} className="sm:max-w-xs">
        <Select value={all ? 'all' : 'active'} onChange={(e) => setParams(e.target.value === 'all' ? { status: 'all' } : {}, { replace: true })}>
          <option value="active">{t('mandates.filterActive')}</option>
          <option value="all">{t('mandates.filterAll')}</option>
        </Select>
      </Field>
      {body}
      {creating && <CreateMandateDialog onClose={() => setCreating(false)} />}
    </div>
  );
}

function RefLink({ m }: { m: Mandate }) {
  return (
    <Link to={`/mandate?id=${encodeURIComponent(m.id)}`} className="text-primary inline-flex min-h-12 min-w-12 items-center underline-offset-4 hover:underline">
      {m.reference}
    </Link>
  );
}

/** The day of signature only from 1024 px: between 840 and 1023 px the table would overflow; the page of the mandate names it. */
const SIGNED_COLUMN = 'hidden lg:table-cell';

function MandateTable({ mandates, lang }: { mandates: Mandate[]; lang: string }) {
  const { t } = useTranslation();
  const th = 'p-2 text-start';
  return (
    <div className="overflow-x-auto">
      <table className="text-body-medium w-full border-collapse">
        <caption className="sr-only">{t('mandates.title')}</caption>
        <thead>
          <tr className="text-label-large text-on-surface-variant border-outline-variant border-b">
            <th scope="col" className={th}>
              {t('mandates.col.reference')}
            </th>
            <th scope="col" className={th}>
              {t('mandates.col.holder')}
            </th>
            <th scope="col" className={th}>
              {t('mandates.col.iban')}
            </th>
            <th scope="col" className={th}>
              {t('mandates.col.status')}
            </th>
            <th scope="col" className={cn(th, SIGNED_COLUMN)}>
              {t('mandates.col.signed')}
            </th>
            <th scope="col" className={th}>
              {t('mandates.col.end')}
            </th>
            <th scope="col" className="p-2 text-end">
              {t('mandates.col.payers')}
            </th>
          </tr>
        </thead>
        <tbody>
          {mandates.map((m) => (
            <tr key={m.id} className="border-outline-variant border-b align-top">
              <th scope="row" className="p-2 text-start font-normal">
                <RefLink m={m} />
              </th>
              <td className="p-2 break-words">
                {m.holder_name}
                {m.amend_pending && <p className="text-body-small text-on-surface-variant">{t('mandates.amendPending')}</p>}
              </td>
              <td className="p-2 font-mono whitespace-nowrap">{m.iban}</td>
              <td className="p-2">
                <MandateStatusBadge status={m.status} />
              </td>
              <td className={cn('p-2', SIGNED_COLUMN)}>{formatDay(m.signed_on, lang)}</td>
              <td className="p-2">{endText(m, t, lang)}</td>
              <td className="p-2 text-end tabular-nums">{m.payers.length}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function MandateCards({ mandates, lang }: { mandates: Mandate[]; lang: string }) {
  const { t } = useTranslation();
  return (
    <ul className="flex flex-col gap-2">
      {mandates.map((m) => (
        <li key={m.id} className="bg-surface-container-low border-outline-variant flex flex-col gap-2 rounded-medium border p-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 className="text-title-medium break-words">
              <RefLink m={m} />
            </h2>
            <MandateStatusBadge status={m.status} />
          </div>
          <dl className="text-body-medium grid grid-cols-2 gap-x-4 gap-y-1">
            <dt className="text-on-surface-variant">{t('mandates.col.holder')}</dt>
            <dd className="text-end break-words">{m.holder_name}</dd>
            <dt className="text-on-surface-variant">{t('mandates.col.iban')}</dt>
            <dd className="text-end font-mono">{m.iban}</dd>
            <dt className="text-on-surface-variant">{t('mandates.col.signed')}</dt>
            <dd className="text-end">{formatDay(m.signed_on, lang)}</dd>
            <dt className="text-on-surface-variant">{t('mandates.col.end')}</dt>
            <dd className="text-end">{endText(m, t, lang)}</dd>
            <dt className="text-on-surface-variant">{t('mandates.col.payers')}</dt>
            <dd className="text-end tabular-nums">{m.payers.length}</dd>
          </dl>
          {m.amend_pending && <p className="text-body-small text-on-surface-variant">{t('mandates.amendPending')}</p>}
        </li>
      ))}
    </ul>
  );
}

type Errors = Partial<Record<'name' | 'holder' | 'iban' | 'signed' | 'members', string>>;

/**
 * "Mandat anlegen": account holder (member or not), IBAN, the day of the
 * signature and the members it pays for. Every field is checked before
 * anything is sent; the first wrong one gets the focus. An IBAN stored at
 * another mandate (409 iban_exists) asks once more, naming that mandate;
 * only "Trotzdem anlegen" sends again, with allow_duplicate. The typed
 * IBAN lives only in this dialog: closing it forgets it.
 */
export function CreateMandateDialog({ onClose }: { onClose: () => void }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const online = useOnline();
  const me = useMe();
  const members = useMembers();
  const navigate = useNavigate();
  const qc = useQueryClient();
  const id = useId();
  const today = me.data?.today ?? '';
  const bounds = signedOnBounds(today);

  const [name, setName] = useState('');
  const [isMember, setIsMember] = useState(true);
  const [holder, setHolder] = useState('');
  const [iban, setIban] = useState('');
  const [signed, setSigned] = useState('');
  const [chosen, setChosen] = useState<string[]>([]);
  const [errors, setErrors] = useState<Errors>({});
  const [busy, setBusy] = useState(false);
  const sending = useRef(false);
  const [error, setError] = useState<unknown>(null);
  const [duplicate, setDuplicate] = useState<{ reference: string; input: NewMandate } | null>(null);
  const formRef = useRef<HTMLFormElement>(null);
  const questionRef = useRef<HTMLParagraphElement>(null);

  useEffect(() => {
    if (Object.keys(errors).length > 0) formRef.current?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
  }, [errors]);
  useEffect(() => {
    if (duplicate) questionRef.current?.focus();
  }, [duplicate]);

  const check = (): NewMandate | null => {
    const e: Errors = {};
    if (!validHolderName(name)) e.name = t('mandates.form.nameInvalid', { max: HOLDER_NAME_MAX });
    if (isMember && !holder) e.holder = t('form.memberMissing');
    if (!validIBAN(normalIBAN(iban))) e.iban = t('mandates.form.ibanInvalid');
    if (!inDays(signed, bounds)) e.signed = t('form.dayRange', { min: formatDay(bounds.min, lang), max: today ? formatDay(today, lang) : '' });
    if (chosen.length < MANDATE_MEMBERS.min || chosen.length > MANDATE_MEMBERS.max) e.members = t('mandates.form.membersInvalid', MANDATE_MEMBERS);
    setErrors(e);
    if (Object.keys(e).length > 0) return null;
    return { holder_name: name.trim(), holder_member: isMember ? holder : null, iban: normalIBAN(iban), signed_on: signed, members: chosen };
  };

  const send = async (input: NewMandate) => {
    if (sending.current) return;
    sending.current = true;
    setBusy(true);
    setError(null);
    try {
      const m = await api.createMandate(input);
      await qc.invalidateQueries({ queryKey: keys.mandates });
      setIban('');
      void navigate(`/mandate?id=${encodeURIComponent(m.id)}`, { state: { created: true } });
    } catch (e) {
      sending.current = false;
      setBusy(false);
      if (e instanceof ApiError && e.code === 'iban_exists' && !input.allow_duplicate) {
        setDuplicate({ reference: e.reference ?? '', input });
        return;
      }
      setDuplicate(null);
      if (e instanceof ApiError && e.code === 'iban_outside_eea') {
        setErrors({ iban: t('error.ibanOutsideEEA') });
        return;
      }
      setError(e);
    }
  };

  const close = () => {
    setIban('');
    onClose();
  };

  const add = (member: string) => {
    if (member && !chosen.includes(member)) setChosen([...chosen, member]);
  };

  return (
    <Modal open labelledBy={`${id}-title`} onClose={close}>
      {duplicate ? (
        <div className="flex flex-col gap-4">
          <h2 id={`${id}-title`} className="text-headline-small">
            {t('mandates.duplicateTitle')}
          </h2>
          <p ref={questionRef} tabIndex={-1} className="text-body-large outline-none">
            {t('mandates.duplicateText', { reference: duplicate.reference })}
          </p>
          <DialogError error={error} />
          <div className="flex flex-wrap justify-end gap-2">
            <Button type="button" variant="ghost" onClick={() => setDuplicate(null)} data-autofocus>
              {t('action.cancel')}
            </Button>
            <Button type="button" disabled={busy || !online} onClick={() => void send({ ...duplicate.input, allow_duplicate: true })}>
              {t('mandates.duplicateConfirm')}
            </Button>
          </div>
        </div>
      ) : (
        <form
          ref={formRef}
          noValidate
          className="flex flex-col gap-4"
          onSubmit={(e) => {
            e.preventDefault();
            const input = check();
            if (input) void send(input);
          }}
        >
          <h2 id={`${id}-title`} className="text-headline-small">
            {t('mandates.createTitle')}
          </h2>
          <fieldset className="flex flex-col gap-2">
            <legend className="text-label-large mb-1">{t('mandates.form.holderKind')}</legend>
            <label className="text-body-large flex min-h-12 items-center gap-3">
              <input type="radio" name={`${id}-kind`} className="accent-primary size-5" checked={isMember} onChange={() => setIsMember(true)} />
              {t('mandates.form.holderMember')}
            </label>
            <label className="text-body-large flex min-h-12 items-center gap-3">
              <input
                type="radio"
                name={`${id}-kind`}
                className="accent-primary size-5"
                checked={!isMember}
                onChange={() => {
                  setIsMember(false);
                  setHolder('');
                }}
              />
              {t('mandates.form.holderNone')}
            </label>
            {isMember && (
              <MemberPicker
                label={t('mandates.form.holder')}
                members={members.data ?? []}
                value={holder}
                error={errors.holder}
                onChange={(m) => {
                  setHolder(m);
                  const picked = members.byId.get(m);
                  if (picked && name.trim() === '') setName(fullName(picked));
                }}
              />
            )}
          </fieldset>
          <Field label={t('mandates.form.name')} hint={t('mandates.form.nameHint', { max: HOLDER_NAME_MAX })} error={errors.name}>
            <Input value={name} onChange={(e) => setName(e.target.value)} autoComplete="off" maxLength={HOLDER_NAME_MAX * 2} />
          </Field>
          <Field label={t('mandates.form.iban')} hint={t('mandates.form.ibanHint')} error={errors.iban}>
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
          <Field
            label={t('mandates.form.signed')}
            hint={t('form.dayHint', { min: formatDay(bounds.min, lang), max: today ? formatDay(today, lang) : '' })}
            error={errors.signed}
          >
            <Input type="date" value={signed} min={bounds.min} max={today || undefined} onChange={(e) => setSigned(e.target.value)} />
          </Field>
          <MemberList
            label={t('mandates.form.members')}
            hint={t('mandates.form.membersHint', MANDATE_MEMBERS)}
            members={members.data ?? []}
            byId={members.byId}
            chosen={chosen}
            error={errors.members}
            onAdd={add}
            onRemove={(m) => setChosen(chosen.filter((x) => x !== m))}
          />
          <DialogError error={error} />
          <div className="flex flex-wrap items-center justify-end gap-2">
            <Button type="button" variant="ghost" onClick={close}>
              {t('action.cancel')}
            </Button>
            <Button type="submit" disabled={busy || !online}>
              {t('mandates.createSubmit')}
            </Button>
          </div>
        </form>
      )}
    </Modal>
  );
}
