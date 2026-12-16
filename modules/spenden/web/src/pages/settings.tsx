import { Plus } from 'lucide-react';
import { type Dispatch, type ReactNode, type SetStateAction, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Select } from '@vereinos/ui/components/select';
import { Textarea } from '@vereinos/ui/components/textarea';
import { keys, useChange, useCoreClub, useExemptions, useExemptionStatus, useMailCounts, useMe, useSettings } from '@/api/hooks';
import { StatusBanners } from '@/components/banners';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { Switch } from '@/components/switch';
import { Field } from '@/components/field';
import { FormDialog } from '@/components/form-dialog';
import { Message } from '@/components/message';
import { HelpLink, PageHeader } from '@/components/page';
import { ChangeError, Empty, ErrorView, Loading } from '@/components/states';
import { focusFirstError, YesNo } from '@/components/yes-no';
import { api, ApiError } from '@/lib/api';
import { formatDay, formatTime } from '@/lib/format';
import { inDays, issuedBounds, LIMITS, PURPOSES, validPeriodTo, validText } from '@/lib/limits';
import { usePermissions } from '@/lib/rights';
import { sameClubName } from '@/lib/setup';
import { EXEMPTION_KINDS, type Exemption, type ExemptionInput, type ExemptionKind, type Settings, type SettingsInput } from '@/types';

/** The default role of the notifications; the field shows it as placeholder. */
export const DEFAULT_ROLE = 'vorstand';

export interface ClubDraft {
  club_name: string;
  street: string;
  postcode: string;
  city: string;
  tax_office: string;
  tax_number: string;
  signer_name: string;
  notify_role: string;
  fee_clause: boolean | null;
  member_mail: boolean;
}

export function draftOf(s: Settings): ClubDraft {
  return {
    club_name: s.club_name ?? '',
    street: s.club_address?.street ?? '',
    postcode: s.club_address?.postcode ?? '',
    city: s.club_address?.city ?? '',
    tax_office: s.tax_office ?? '',
    tax_number: s.tax_number ?? '',
    signer_name: s.signer_name ?? '',
    notify_role: s.notify_role === DEFAULT_ROLE ? '' : s.notify_role,
    fee_clause: s.fee_clause,
    member_mail: s.member_mail,
  };
}

/** The body of PUT /api/settings: always every field, so fee_clause never falls back to unanswered. */
export function settingsInput(d: ClubDraft): SettingsInput {
  const opt = (s: string) => (s.trim() === '' ? null : s.trim());
  return {
    club_name: d.club_name.trim(),
    club_address: { street: d.street.trim(), postcode: d.postcode.trim(), city: d.city.trim() },
    tax_office: d.tax_office.trim(),
    tax_number: opt(d.tax_number),
    signer_name: opt(d.signer_name),
    notify_role: opt(d.notify_role),
    fee_clause: d.fee_clause,
    member_mail: d.member_mail,
  };
}

export function clubProblems(d: ClubDraft): Record<string, string> {
  const p: Record<string, string> = {};
  if (!validText(d.club_name, LIMITS.clubName)) p.club_name = 'settings.club.required';
  if (!validText(d.street, LIMITS.addressPart)) p.street = 'settings.club.required';
  if (!validText(d.postcode, LIMITS.addressPart)) p.postcode = 'settings.club.required';
  if (!validText(d.city, LIMITS.addressPart)) p.city = 'settings.club.required';
  if (!validText(d.tax_office, LIMITS.taxOffice)) p.tax_office = 'settings.club.required';
  if (!validText(d.tax_number, LIMITS.taxNumber, 0)) p.tax_number = 'settings.club.tooLong';
  if (!validText(d.signer_name, LIMITS.signer, 0)) p.signer_name = 'settings.club.tooLong';
  if (!validText(d.notify_role, LIMITS.role, 0)) p.notify_role = 'settings.club.tooLong';
  return p;
}

export function SettingsPage() {
  const { t } = useTranslation();
  const may = usePermissions();
  const settings = useSettings();
  const [message, setMessage] = useState<string | null>(null);
  return (
    <section className="flex flex-col gap-6">
      <PageHeader
        title={t('settings.title')}
        help="/hilfe/spenden#einstellungen"
        actions={
          may.setup && (
            <Button asChild variant="outline">
              <Link to="/setup">{t('settings.wizard')}</Link>
            </Button>
          )
        }
      />
      <StatusBanners exemption />
      <Message text={message} />
      {settings.isPending ? (
        <Loading />
      ) : settings.isError ? (
        <ErrorView error={settings.error} retry={() => void settings.refetch()} />
      ) : (
        <>
          <ClubForm key={settings.data.updated_at ?? 'new'} settings={settings.data} onSaved={setMessage} />
          <Backup settings={settings.data} />
        </>
      )}
      <Exemptions onMessage={setMessage} />
    </section>
  );
}

function ClubForm({ settings, onSaved }: { settings: Settings; onSaved: (m: string) => void }) {
  const { t, i18n } = useTranslation();
  const may = usePermissions();
  const formRef = useRef<HTMLFormElement>(null);
  const [draft, setDraft] = useState<ClubDraft>(() => draftOf(settings));
  const [problems, setProblems] = useState<Record<string, string>>({});
  const save = useChange((s: SettingsInput) => api.putSettings(s), [keys.settings, keys.setup]);
  const readOnly = !may.setup;
  const roleUnknown = save.error instanceof ApiError && save.error.code === 'unknown_role';
  const err = (k: string) => (problems[k] ? t(problems[k], { max: 0 }) : k === 'notify_role' && roleUnknown ? t('error.code.unknown_role') : undefined);
  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    if (readOnly || save.isPending) return;
    const p = clubProblems(draft);
    setProblems(p);
    if (Object.keys(p).length > 0) {
      focusFirstError(formRef.current);
      return;
    }
    // Not mutate's own callbacks: the fresh settings mount the form anew
    // (key updated_at) before every list is loaded again, and an unmounted
    // form would never hear of the success.
    void save.mutateAsync(settingsInput(draft)).then(
      () => onSaved(t('settings.club.saved')),
      (error: unknown) => {
        if (error instanceof ApiError && error.code === 'unknown_role') focusFirstError(formRef.current);
      },
    );
  };
  return (
    <form ref={formRef} noValidate onSubmit={submit} className="flex flex-col gap-4" aria-labelledby="einstellungen">
      <h2 id="einstellungen" className="text-title-large">
        {t('settings.club.title')}
      </h2>
      <ClubFields
        draft={draft}
        setDraft={setDraft}
        error={err}
        readOnly={readOnly}
        savedName={settings.club_name}
        fee={<FeeClause value={draft.fee_clause} onChange={(v) => setDraft((d) => ({ ...d, fee_clause: v }))} disabled={readOnly} />}
      />
      <MemberMail value={draft.member_mail} onChange={(v) => setDraft((d) => ({ ...d, member_mail: v }))} disabled={readOnly} />
      {!roleUnknown && <ChangeError error={save.error} />}
      {settings.updated_at && <p className="text-body-small text-on-surface-variant">{t('settings.club.updated', { at: formatTime(settings.updated_at, i18n.language) })}</p>}
      {!readOnly && (
        <Button type="submit" className="self-start" disabled={save.isPending}>
          {t('action.save')}
        </Button>
      )}
    </form>
  );
}

/**
 * The fields of the club data, shared by /settings and the setup wizard;
 * fee is put between the signer and the role (the question on membership
 * fees on /settings). nameHint stands at the name (the wizard: taken from
 * the core); else, if the saved name differs from the name at the core, a
 * hint gives the latter (spelling alone, see sameClubName, is no
 * difference). The draft never changes by it: the name on the receipts
 * must match the notice of the tax office.
 */
export function ClubFields({
  draft,
  setDraft,
  error,
  readOnly,
  savedName,
  nameHint,
  fee,
}: {
  draft: ClubDraft;
  setDraft: Dispatch<SetStateAction<ClubDraft>>;
  error: (k: keyof ClubDraft) => string | undefined;
  readOnly: boolean;
  /** settings.club_name: null while no name was ever saved. */
  savedName: string | null;
  nameHint?: string;
  fee?: ReactNode;
}) {
  const { t } = useTranslation();
  const may = usePermissions();
  const coreName = useCoreClub(may.setup).data ?? null;
  const differs = savedName !== null && coreName !== null && !sameClubName(savedName, coreName);
  const set = (k: keyof ClubDraft) => (e: React.ChangeEvent<HTMLInputElement>) => setDraft((d) => ({ ...d, [k]: e.target.value }));
  const input = (k: keyof ClubDraft, label: string, max: number, extra: { hint?: string; liveHint?: boolean; placeholder?: string } = {}) => (
    <Field label={label} hint={extra.hint} liveHint={extra.liveHint} error={error(k)}>
      <Input value={String(draft[k] ?? '')} onChange={set(k)} readOnly={readOnly} maxLength={max} placeholder={extra.placeholder} autoComplete="off" />
    </Field>
  );
  return (
    <>
      {input('club_name', t('settings.club.name'), LIMITS.clubName, {
        hint: nameHint ?? (differs ? t('settings.club.coreNameDiffers', { name: coreName }) : undefined),
        // The name of the core may come after the first render.
        liveHint: true,
      })}
      {input('street', t('settings.club.street'), LIMITS.addressPart)}
      <div className="grid grid-cols-[minmax(0,1fr)_minmax(0,2fr)] gap-3">
        {input('postcode', t('settings.club.postcode'), LIMITS.addressPart)}
        {input('city', t('settings.club.city'), LIMITS.addressPart)}
      </div>
      {input('tax_office', t('settings.club.taxOffice'), LIMITS.taxOffice, { hint: t('settings.club.taxOfficeHint') })}
      {input('tax_number', t('settings.club.taxNumber'), LIMITS.taxNumber)}
      {input('signer_name', t('settings.club.signer'), LIMITS.signer)}
      {fee}
      {input('notify_role', t('settings.club.role'), LIMITS.role, { hint: t('settings.club.roleHint'), placeholder: DEFAULT_ROLE })}
    </>
  );
}

/** The question on membership fees (fee_clause) with its hint and help, shared by /settings and the setup wizard. */
export function FeeClause({ value, onChange, disabled }: { value: boolean | null; onChange: (v: boolean) => void; disabled: boolean }) {
  const { t } = useTranslation();
  return (
    <>
      <YesNo question={t('question.fee_clause')} hint={t('settings.club.feeClauseHint')} value={value} onChange={onChange} disabled={disabled} />
      <HelpLink href="/hilfe/spenden#mitgliedsbeitrag" label={t('settings.club.feeClauseHelp')} className="self-start" />
    </>
  );
}

/**
 * The switch of the mail "receipt ready" (member_mail), saved with the
 * club data; with spenden.einrichten also how many mails wait, went to
 * VereinOS, were left out or failed (only counts).
 */
function MemberMail({ value, onChange, disabled }: { value: boolean; onChange: (v: boolean) => void; disabled: boolean }) {
  const { t } = useTranslation();
  const hintId = useId();
  return (
    <div className="flex flex-col gap-1">
      {disabled ? (
        <p className="text-body-large">{t(value ? 'settings.memberMail.on' : 'settings.memberMail.off')}</p>
      ) : (
        <Switch checked={value} onChange={onChange} label={t('settings.memberMail.label')} describedBy={hintId} />
      )}
      <div id={hintId} className="text-body-medium text-on-surface-variant flex flex-col gap-1">
        <p>{t('settings.memberMail.hint')}</p>
        <p>{t('settings.memberMail.requires')}</p>
        {!disabled && <p>{t('settings.memberMail.save')}</p>}
      </div>
      {!disabled && <MailCounts />}
      <div className="flex flex-wrap gap-x-2">
        <HelpLink href="/hilfe/spenden-mail" label={t('settings.memberMail.help')} />
        <HelpLink href="/hilfe/e-mail" label={t('settings.memberMail.mailHelp')} />
      </div>
    </div>
  );
}

/** The mails "receipt ready" so far per state; nothing while loading, failed or before the first. */
function MailCounts() {
  const { t } = useTranslation();
  const counts = useMailCounts();
  const c = counts.data;
  if (!c || c.pending + c.queued + c.skipped + c.failed === 0) return null;
  return (
    <div className="text-body-medium flex flex-col gap-1">
      <p>{t('settings.memberMail.counts', { ...c })}</p>
      <p className="text-on-surface-variant">{t('settings.memberMail.countsHint')}</p>
    </div>
  );
}

function Backup({ settings }: { settings: Settings }) {
  const may = usePermissions();
  const confirm = useChange(() => api.confirmBackup(), [keys.settings, keys.setup]);
  return (
    <BackupBox
      settings={settings}
      canConfirm={may.setup}
      busy={confirm.isPending}
      error={confirm.error}
      onConfirm={() => confirm.mutateAsync(undefined).then(
        () => true,
        () => false,
      )}
    />
  );
}

/**
 * The box of the backup: confirmed with its time, or the tick (only with
 * canConfirm) and its hint; shared by /settings and the setup wizard,
 * which has the title as heading of its own (heading false).
 */
export function BackupBox({
  settings,
  canConfirm,
  busy,
  error,
  onConfirm,
  heading = true,
}: {
  settings: Settings;
  canConfirm: boolean;
  busy: boolean;
  error: unknown;
  /** Sends the confirmation; false when it failed, which clears the tick. */
  onConfirm(): Promise<boolean>;
  heading?: boolean;
}) {
  const { t, i18n } = useTranslation();
  const [ticked, setTicked] = useState(false);
  return (
    <section className="flex flex-col gap-2" aria-labelledby={heading ? 'backup' : undefined} aria-label={heading ? undefined : t('settings.backup.title')}>
      {heading && (
        <h2 id="backup" className="text-title-large">
          {t('settings.backup.title')}
        </h2>
      )}
      {settings.backup_confirmed_at ? (
        <p className="text-body-large">{t('settings.backup.confirmed', { at: formatTime(settings.backup_confirmed_at, i18n.language) })}</p>
      ) : (
        <>
          {canConfirm ? (
            <label className="text-body-large flex min-h-12 items-center gap-3">
              <input
                type="checkbox"
                className="accent-primary size-5 shrink-0"
                checked={ticked}
                disabled={busy}
                onChange={(e) => {
                  if (!e.target.checked) return;
                  setTicked(true);
                  void onConfirm().then((ok) => {
                    if (!ok) setTicked(false);
                  });
                }}
              />
              {t('settings.backup.label')}
            </label>
          ) : (
            <p className="text-body-large">{t('settings.backup.open')}</p>
          )}
          <p className="text-body-medium text-on-surface-variant">{t('settings.backup.hint')}</p>
          <ChangeError error={error} />
        </>
      )}
    </section>
  );
}

interface ExemptionDraft {
  kind: ExemptionKind | '';
  office: string;
  issued_on: string;
  period_to: string;
  purposes: string;
}

const EMPTY_EXEMPTION: ExemptionDraft = { kind: '', office: '', issued_on: '', period_to: '', purposes: '' };

/** The purposes of the field, one per line, without empty lines. */
export function purposesOf(text: string): string[] {
  return text
    .split('\n')
    .map((p) => p.trim())
    .filter(Boolean);
}

/**
 * The notices of the tax office: list, "Bescheid eintragen" and, with
 * canDelete, deleting; shared by /settings and the setup wizard (which
 * only enters).
 */
export function Exemptions({ onMessage, canDelete = true }: { onMessage: (m: string) => void; canDelete?: boolean }) {
  const { t, i18n } = useTranslation();
  const may = usePermissions();
  const today = useMe().data?.today ?? '';
  const list = useExemptions();
  const status = useExemptionStatus();
  const [open, setOpen] = useState(false);
  const [draft, setDraft] = useState<ExemptionDraft>(EMPTY_EXEMPTION);
  const [problems, setProblems] = useState<Record<string, string>>({});
  const [deleting, setDeleting] = useState<Exemption | null>(null);
  const formRef = useRef<HTMLDivElement>(null);
  const create = useChange((e: ExemptionInput) => api.createExemption(e), [keys.exemptions, keys.setup]);
  const remove = useChange((id: string) => api.deleteExemption(id), [keys.exemptions, keys.setup]);
  const lang = i18n.language;
  const bounds = issuedBounds(today || '1900-01-01');

  const close = () => {
    setOpen(false);
    setDraft(EMPTY_EXEMPTION);
    setProblems({});
    create.reset();
  };
  const submit = () => {
    const p: Record<string, string> = {};
    if (!draft.kind) p.kind = 'exemptions.form.kindMissing';
    if (!validText(draft.office, LIMITS.office)) p.office = 'exemptions.form.officeInvalid';
    if (!inDays(draft.issued_on, bounds)) p.issued_on = 'exemptions.form.issuedInvalid';
    const period = draft.period_to.trim() === '' ? null : Number(draft.period_to);
    if (period === null ? draft.kind !== 'FESTSTELLUNG_60A' : !inDays(draft.issued_on, bounds) || !validPeriodTo(period, draft.issued_on)) {
      p.period_to = 'exemptions.form.periodInvalid';
    }
    const purposes = purposesOf(draft.purposes);
    if (purposes.length < PURPOSES.min || purposes.length > PURPOSES.max || purposes.some((x) => !validText(x, LIMITS.purpose))) {
      p.purposes = 'exemptions.form.purposesInvalid';
    }
    setProblems(p);
    if (Object.keys(p).length > 0 || !draft.kind) {
      focusFirstError(formRef.current);
      return;
    }
    create.mutate(
      { kind: draft.kind, office: draft.office.trim(), issued_on: draft.issued_on, period_to: period, purposes },
      {
        onSuccess: () => {
          close();
          onMessage(t('exemptions.created'));
        },
      },
    );
  };
  const err = (k: string) => (problems[k] ? t(problems[k], { max: formatDay(bounds.max, lang), min: PURPOSES.min, most: PURPOSES.max }) : undefined);
  const s = status.data;

  return (
    <section className="flex flex-col gap-3" aria-labelledby="bescheide">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id="bescheide" className="text-title-large">
          {t('exemptions.title')}
        </h2>
        <div className="flex flex-wrap items-center gap-2">
          <HelpLink href="/hilfe/spenden#bescheide" />
          {may.setup && (
            <Button onClick={() => setOpen(true)}>
              <Plus aria-hidden="true" />
              {t('exemptions.create')}
            </Button>
          )}
        </div>
      </div>
      {s?.state === 'ok' && s.valid_until && <p className="text-body-large">{t('exemptions.validUntil', { date: formatDay(s.valid_until, lang) })}</p>}
      {list.isPending ? (
        <Loading />
      ) : list.isError ? (
        <ErrorView error={list.error} retry={() => void list.refetch()} />
      ) : list.data.length === 0 ? (
        <Empty title={t('exemptions.empty')} text={t('exemptions.emptyText')} />
      ) : (
        <ul className="flex flex-col gap-3">
          {list.data.map((e) => (
            <li key={e.id} className="bg-surface-container-low border-outline-variant flex flex-col gap-1 rounded-medium border p-4">
              <span className="text-title-medium">{t(`exemptionKind.${e.kind}`)}</span>
              <span className="text-body-medium">
                {t('exemptions.line', { office: e.office, date: formatDay(e.issued_on, lang) })}
                {e.period_to !== null && ` · ${t('exemptions.period', { year: e.period_to })}`}
              </span>
              <span className="text-body-medium text-on-surface-variant break-words">{t('exemptions.purposes', { purposes: e.purposes.join(', ') })}</span>
              {e.id === s?.basis_id && <span className="text-body-small text-on-surface-variant">{t('exemptions.basis')}</span>}
              {may.setup && canDelete && (
                <Button
                  variant="outline"
                  className="self-start"
                  onClick={() => setDeleting(e)}
                  aria-label={t('exemptions.deleteLabel', { kind: t(`exemptionKind.${e.kind}`), date: formatDay(e.issued_on, lang) })}
                >
                  {t('exemptions.delete')}
                </Button>
              )}
            </li>
          ))}
        </ul>
      )}
      {may.setup && (
        <>
          <FormDialog open={open} title={t('exemptions.createTitle')} submit={t('exemptions.createSubmit')} busy={create.isPending} error={create.error} onSubmit={submit} onClose={close}>
            <div ref={formRef} className="flex flex-col gap-4">
              <Field label={t('exemptions.form.kind')} error={err('kind')}>
                <Select value={draft.kind} onChange={(e) => setDraft((d) => ({ ...d, kind: e.target.value as ExemptionKind | '' }))}>
                  <option value="">{t('exemptions.form.kindChoose')}</option>
                  {EXEMPTION_KINDS.map((k) => (
                    <option key={k} value={k}>
                      {t(`exemptionKind.${k}`)}
                    </option>
                  ))}
                </Select>
              </Field>
              <Field label={t('exemptions.form.office')} hint={t('settings.club.taxOfficeHint')} error={err('office')}>
                <Input value={draft.office} onChange={(e) => setDraft((d) => ({ ...d, office: e.target.value }))} maxLength={LIMITS.office} autoComplete="off" />
              </Field>
              <Field label={t('exemptions.form.issued')} error={err('issued_on')}>
                <Input type="date" value={draft.issued_on} max={bounds.max} onChange={(e) => setDraft((d) => ({ ...d, issued_on: e.target.value }))} />
              </Field>
              <Field label={t('exemptions.form.period')} hint={t('exemptions.form.periodHint')} error={err('period_to')}>
                <Input inputMode="numeric" value={draft.period_to} onChange={(e) => setDraft((d) => ({ ...d, period_to: e.target.value }))} maxLength={4} autoComplete="off" />
              </Field>
              <Field label={t('exemptions.form.purposes')} hint={t('exemptions.form.purposesHint')} error={err('purposes')}>
                <Textarea rows={4} value={draft.purposes} onChange={(e) => setDraft((d) => ({ ...d, purposes: e.target.value }))} />
              </Field>
            </div>
          </FormDialog>
          <ConfirmDialog
            open={deleting !== null}
            title={t('exemptions.deleteTitle')}
            text={deleting ? t('exemptions.deleteText', { kind: t(`exemptionKind.${deleting.kind}`), date: formatDay(deleting.issued_on, lang) }) : ''}
            confirm={t('exemptions.delete')}
            busy={remove.isPending}
            onCancel={() => {
              remove.reset();
              setDeleting(null);
            }}
            onConfirm={() =>
              deleting &&
              remove.mutate(deleting.id, {
                onSuccess: () => {
                  setDeleting(null);
                  onMessage(t('exemptions.deleted'));
                },
              })
            }
          >
            {remove.error !== null && (
              <div className="mb-4">
                <ChangeError error={remove.error} context="exemption" />
              </div>
            )}
          </ConfirmDialog>
        </>
      )}
    </section>
  );
}
