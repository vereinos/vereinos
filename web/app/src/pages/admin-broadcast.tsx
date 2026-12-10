import { useCallback, useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Info, Mail, Pause, Play, Send } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { Select } from '@vereinos/ui/components/select';
import { Dialog } from '@/components/dialog';
import { HelpLink } from '@/components/help-link';
import { Hint } from '@/components/hint';
import { PageHeading } from '@/components/page-heading';
import { ReauthCancelled, useReauth } from '@/components/reauth-dialog';
import { TextAreaField, TextField } from '@/components/text-field';
import { wrapButtonClass } from '@/components/wrap-button';
import { sourceLanguage } from '@/i18n';
import { ApiError } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import {
  cancelBroadcast,
  pauseBroadcast,
  resumeBroadcast,
  getTargets,
  isOpen,
  listBroadcasts,
  loadIntro,
  MAX_BASIS,
  MAX_SUBJECT,
  MAX_TEXT,
  previewBroadcast,
  RIGHT_MAIL_MANDATORY,
  saveIntro,
  sendBroadcast,
  type Preview,
  type Run,
  type Target,
  type Targets,
} from '@/lib/broadcast';
import { getClub, RIGHT_CLUB_WRITE } from '@/lib/club';
import { grantsHave, grantsHaveSomewhere, useGrants } from '@/lib/grants-context';
import { helpHref } from '@/lib/help';
import { MAIL_PATH } from '@/lib/mail';
import { useApiError } from '@/lib/use-api-error';

type Load =
  | { state: 'loading' }
  | { state: 'error'; forbidden: boolean }
  | { state: 'ready'; targets: Targets; runs: Run[] };

type Step = 'target' | 'text' | 'preview';

interface Draft {
  /** "department:<id>", "group:<id>" or CLUB (only mandatory); "" while none is chosen. */
  target: string;
  subject: string;
  text: string;
  /** A mandatory notice under the statutes: also to members who objected. */
  mandatory: boolean;
  /** The rule a mandatory notice rests on ("§ 9 Abteilungsordnung"); required within a scope. */
  basis: string;
}

const EMPTY: Draft = { target: '', subject: '', text: '', mandatory: false, basis: '' };
const CLUB = 'club:';

function parseTarget(value: string, mandatory: boolean): Target | null {
  if (value === CLUB) return mandatory ? { kind: 'club', id: '' } : null;
  const [kind, id] = value.split(':', 2);
  if ((kind !== 'department' && kind !== 'group') || !id) return null;
  return { kind, id };
}

/**
 * Verwaltung → Rundmail (/verwaltung/rundmail): a mail to the members of a
 * department or a group. A short introduction explains the rules first
 * ("Later", "Not now"); then target, text and a preview with the numbers
 * and the footer the core adds; only "Send" in the preview sends. Below,
 * the runs with their counters. Sending asks for a fresh confirmation.
 */
export function AdminBroadcastPage() {
  const { t } = useTranslation();
  const handleError = useApiError();
  const [load, setLoad] = useState<Load>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [intro, setIntro] = useState(() => loadIntro() === 'open');
  const [introNote, setIntroNote] = useState('');
  const failed = useCallback(
    (err: unknown): Load => ({ state: 'error', forbidden: handleError(err) === 'forbidden' }),
    [handleError],
  );

  useEffect(() => {
    const controller = new AbortController();
    setLoad({ state: 'loading' });
    Promise.all([getTargets(controller.signal), listBroadcasts(controller.signal)]).then(
      ([targets, runs]) => !controller.signal.aborted && setLoad({ state: 'ready', targets, runs }),
      (err: unknown) => !controller.signal.aborted && setLoad(failed(err)),
    );
    return () => controller.abort();
  }, [attempt, failed]);

  const reloadRuns = useCallback(async () => {
    try {
      const runs = await listBroadcasts();
      setLoad((l) => (l.state === 'ready' ? { ...l, runs } : l));
    } catch (err) {
      handleError(err);
    }
  }, [handleError]);

  // Open runs change while the worker sends: look again now and then.
  const hasOpen = load.state === 'ready' && load.runs.some(isOpen);
  useEffect(() => {
    if (!hasOpen) return;
    const timer = window.setInterval(() => void reloadRuns(), 10_000);
    return () => window.clearInterval(timer);
  }, [hasOpen, reloadRuns]);

  if (load.state === 'loading') {
    return (
      <div className="flex flex-col gap-6">
        <PageHeading>{t('broadcast.title')}</PageHeading>
        <p role="status" className="text-body-large">
          {t('broadcast.loading')}
        </p>
      </div>
    );
  }
  if (load.state === 'error') {
    return (
      <div className="flex flex-col gap-6">
        <PageHeading>{t('broadcast.title')}</PageHeading>
        <p role="alert" className="text-body-large">
          {t(load.forbidden ? 'broadcast.error.forbidden' : 'broadcast.error.load')}
        </p>
        {!load.forbidden && (
          <Button variant="outline" className="self-start" onClick={() => setAttempt((a) => a + 1)}>
            {t('broadcast.retry')}
          </Button>
        )}
      </div>
    );
  }

  return (
    <div className="flex max-w-2xl flex-col gap-8">
      <header className="flex flex-col gap-2">
        <PageHeading>{t('broadcast.title')}</PageHeading>
        <p className="text-body-large text-on-surface-variant">{t('broadcast.intro')}</p>
        <HelpLink href={helpHref('rundmail')}>{t('broadcast.help')}</HelpLink>
      </header>
      {intro ? (
        <IntroCard
          onDone={() => {
            saveIntro('dismissed');
            setIntro(false);
          }}
          onLater={() => {
            setIntro(false);
            setIntroNote(t('broadcast.wizard.laterNote'));
          }}
          onNotNow={() => {
            saveIntro('dismissed');
            setIntro(false);
            setIntroNote(t('broadcast.wizard.notNowNote'));
          }}
        />
      ) : (
        <>
          {introNote && (
            <p role="status" className="text-body-medium text-on-surface-variant">
              {introNote}
            </p>
          )}
          <Button
            variant="ghost"
            className="self-start"
            onClick={() => {
              saveIntro('open');
              setIntroNote('');
              setIntro(true);
            }}
          >
            {t('broadcast.wizard.show')}
          </Button>
          {load.targets.mailbox === 'ready' ? (
            <Compose targets={load.targets} onSent={reloadRuns} />
          ) : (
            <MailboxHint state={load.targets.mailbox} />
          )}
        </>
      )}
      <RunList runs={load.runs} onChanged={reloadRuns} />
    </div>
  );
}

function IntroCard({ onDone, onLater, onNotNow }: { onDone: () => void; onLater: () => void; onNotNow: () => void }) {
  const { t } = useTranslation();
  const titleId = useId();
  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-4 rounded-large bg-surface-container-low p-6" data-intro>
      <h2 id={titleId} className="text-title-large">
        {t('broadcast.wizard.title')}
      </h2>
      <ul className="flex list-disc flex-col gap-2 pl-6 text-body-large">
        <li>{t('broadcast.wizard.single')}</li>
        <li>{t('broadcast.wizard.objection')}</li>
        <li>{t('broadcast.wizard.stored')}</li>
        <li>{t('broadcast.wizard.scope')}</li>
        <li>{t('broadcast.wizard.mandatory')}</li>
        <li>{t('broadcast.wizard.mandatoryScoped')}</li>
        <li>{t('broadcast.wizard.retry')}</li>
        <li>{t('broadcast.wizard.pause')}</li>
      </ul>
      <div className="flex flex-wrap gap-3">
        <Button onClick={onDone}>{t('broadcast.wizard.start')}</Button>
        <Button variant="outline" onClick={onLater}>
          {t('broadcast.wizard.later')}
        </Button>
        <Button variant="ghost" onClick={onNotNow}>
          {t('broadcast.wizard.notNow')}
        </Button>
      </div>
    </section>
  );
}

function MailboxHint({ state }: { state: 'not_configured' | 'password_missing' }) {
  const { t } = useTranslation();
  const grants = useGrants();
  return (
    <div className="flex flex-col gap-2" data-mailbox-hint>
      <p className="flex items-start gap-2 text-body-large">
        <Info aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-primary" />
        {t(state === 'not_configured' ? 'broadcast.mailbox.notConfigured' : 'broadcast.mailbox.passwordMissing')}
      </p>
      {grantsHave(grants, RIGHT_CLUB_WRITE) ? (
        <Link to={MAIL_PATH} className="inline-flex min-h-12 items-center self-start text-primary underline underline-offset-4">
          {t('broadcast.mailbox.setUp')}
        </Link>
      ) : (
        <p className="text-body-medium text-on-surface-variant">{t('broadcast.mailbox.askBoard')}</p>
      )}
    </div>
  );
}

function Compose({ targets, onSent }: { targets: Targets; onSent: () => Promise<void> }) {
  const { t, i18n } = useTranslation();
  const handleError = useApiError();
  const { auth } = useAuth();
  const totp = auth.state === 'ready' && auth.status.account?.factors?.totp === true;
  const { withReauth, dialog } = useReauth(totp);
  // Where a mandatory notice may go is the core's to say: anywhere with the
  // right club-wide, else only to departments marked mandatory.
  const reach = targets.mandatory;
  // Holding core.mail.mandatory but no department where it meets
  // core.mail.broadcast: the switch is missing, so say why.
  const holdsMandatoryRight = grantsHaveSomewhere(useGrants(), RIGHT_MAIL_MANDATORY);
  const [step, setStep] = useState<Step>('target');
  const [draft, setDraft] = useState<Draft>(EMPTY);
  const [errors, setErrors] = useState<Partial<Record<keyof Draft, string>>>({});
  const [preview, setPreview] = useState<Preview | null>(null);
  const [club, setClub] = useState('');
  const [busy, setBusy] = useState(false);
  const [confirm, setConfirm] = useState(false);
  const [message, setMessage] = useState<{ ok: boolean; text: string } | null>(null);
  const lang = sourceLanguage(i18n.language);
  const targetId = useId();
  const mandatoryHintId = useId();
  const stepHeading = useRef<HTMLHeadingElement>(null);
  const inFlight = useRef(false);

  useEffect(() => {
    const controller = new AbortController();
    getClub(controller.signal).then(
      (c) => !controller.signal.aborted && setClub(c.name),
      () => undefined,
    );
    return () => controller.abort();
  }, []);

  // A new step puts the focus on its heading, so screen readers follow.
  const first = useRef(true);
  useEffect(() => {
    if (first.current) {
      first.current = false;
      return;
    }
    stepHeading.current?.focus();
  }, [step]);

  const mandatory = reach !== 'none' && draft.mandatory;
  // Within a scope a mandatory notice goes to the marked departments only.
  const scopedMandatory = mandatory && reach === 'departments';
  const options = [
    ...(mandatory && reach === 'club' ? [{ value: CLUB, name: t('broadcast.target.club'), kind: 'club' as const }] : []),
    ...targets.departments
      .filter((d) => !scopedMandatory || d.mandatory === true)
      .map((d) => ({ value: `department:${d.id}`, name: d.name, kind: 'department' as const })),
    ...(scopedMandatory ? [] : targets.groups.map((g) => ({ value: `group:${g.id}`, name: g.name, kind: 'group' as const }))),
  ];
  const departmentOptions = options.filter((o) => o.kind === 'department');
  const groupOptions = options.filter((o) => o.kind === 'group');
  const targetName = options.find((o) => o.value === draft.target)?.name ?? '';

  function set<K extends keyof Draft>(key: K, value: Draft[K]) {
    setDraft((d) => ({ ...d, [key]: value }));
    setErrors((e) => ({ ...e, [key]: undefined }));
  }

  function setMandatory(on: boolean) {
    // "All members" exists only for a mandatory notice; within a scope only
    // the marked departments do.
    setDraft((d) => {
      const allowed = (value: string) =>
        reach === 'club' ||
        !on ||
        targets.departments.some((o) => o.mandatory === true && value === `department:${o.id}`);
      const keep = (on || d.target !== CLUB) && allowed(d.target);
      return { ...d, mandatory: on, target: keep ? d.target : '' };
    });
    setErrors((e) => ({ ...e, target: undefined }));
  }

  function errorText(err: unknown): string {
    if (err instanceof ApiError) {
      if (err.status === 401) {
        handleError(err);
        return '';
      }
      const known = ['not_found', 'rate_limited', 'no_recipients', 'not_configured', 'password_missing', 'forbidden', 'network'];
      const max: unknown = (err.fields as Record<string, unknown>).max;
      if (
        err.code === 'rate_limited' &&
        ['recipients', 'per_day', 'queued'].includes(err.fields.limit ?? '') &&
        typeof max === 'number'
      ) {
        return t(`broadcast.error.limit.${err.fields.limit}`, { max: new Intl.NumberFormat(i18n.language).format(max) });
      }
      if (err.code === 'forbidden' && mandatory) {
        return t(reach === 'departments' ? 'broadcast.error.mandatoryForbiddenScoped' : 'broadcast.error.mandatoryForbidden');
      }
      if (known.includes(err.code)) return t(`broadcast.error.${err.code}`);
    }
    return t('broadcast.error.generic');
  }

  async function run(action: () => Promise<void>) {
    if (inFlight.current) return;
    inFlight.current = true;
    setBusy(true);
    setMessage(null);
    try {
      await action();
    } catch (err) {
      if (err instanceof ReauthCancelled) return;
      if (err instanceof ApiError && err.code === 'invalid') {
        const next: Partial<Record<keyof Draft, string>> = {};
        for (const [field, code] of Object.entries(err.fields)) {
          if (field === 'subject' || field === 'text' || field === 'basis') {
            next[field] = t(`broadcast.field.${code}`, t('broadcast.field.invalid'));
          }
        }
        if (err.fields.target && !next.subject && !next.text && !next.basis) {
          setErrors({ target: t('broadcast.field.chooseTarget') });
          setStep('target');
          setMessage({ ok: false, text: t('broadcast.error.target') });
          return;
        }
        setErrors(next);
        setStep('text');
        setMessage({ ok: false, text: t('broadcast.error.fields') });
        return;
      }
      setMessage({ ok: false, text: errorText(err) });
    } finally {
      inFlight.current = false;
      setBusy(false);
    }
  }

  function toText(e: FormEvent) {
    e.preventDefault();
    if (!parseTarget(draft.target, mandatory)) {
      setErrors({ target: t('broadcast.field.chooseTarget') });
      return;
    }
    setStep('text');
  }

  function toPreview(e: FormEvent) {
    e.preventDefault();
    const next: Partial<Record<keyof Draft, string>> = {};
    if (!draft.subject.trim()) next.subject = t('broadcast.field.required');
    else if (/[\r\n]/.test(draft.subject)) next.subject = t('broadcast.field.invalid_chars');
    if (!draft.text.trim()) next.text = t('broadcast.field.required');
    if (mandatory) {
      if (scopedMandatory && !draft.basis.trim()) next.basis = t('broadcast.field.required');
      else if (/[\r\n]/.test(draft.basis)) next.basis = t('broadcast.field.invalid_chars');
    }
    if (Object.keys(next).length > 0) {
      setErrors(next);
      return;
    }
    const target = parseTarget(draft.target, mandatory);
    if (!target) return;
    void run(async () => {
      setPreview(await previewBroadcast(target, mandatory));
      setStep('preview');
    });
  }

  function send() {
    setConfirm(false);
    const target = parseTarget(draft.target, mandatory);
    if (!target) return;
    void run(async () => {
      await withReauth(() =>
        sendBroadcast({ target, subject: draft.subject, text: draft.text, lang, mandatory, basis: mandatory ? draft.basis : undefined }),
      );
      setDraft(EMPTY);
      setPreview(null);
      setStep('target');
      setMessage({ ok: true, text: t('broadcast.sent') });
      await onSent();
    });
  }

  const stepNumber = { target: 1, text: 2, preview: 3 }[step];
  const toClub = draft.target === CLUB;
  // To a department the duty may come from its own rules; the core's footer says so too.
  const toDepartment = draft.target.startsWith('department:');
  const mandatoryFooter = toDepartment ? 'broadcast.footer.mandatoryDepartment' : 'broadcast.footer.mandatory';
  const footer = mandatory
    ? [t(club ? mandatoryFooter : `${mandatoryFooter}NoClub`, { club })]
    : [
        t(club ? 'broadcast.footer.member' : 'broadcast.footer.memberNoClub', { club, target: targetName }),
        t('broadcast.footer.unsubscribe'),
      ];
  return (
    <section aria-labelledby={`${targetId}-h`} className="flex flex-col gap-4">
      <p className="text-body-medium text-on-surface-variant">{t('broadcast.step', { n: stepNumber, of: 3 })}</p>
      {step === 'target' && (
        <form noValidate onSubmit={toText} className="flex flex-col gap-4">
          <h2 id={`${targetId}-h`} ref={stepHeading} tabIndex={-1} className="text-title-large focus:outline-hidden">
            {t('broadcast.target.title')}
          </h2>
          {reach === 'none' && holdsMandatoryRight && (
            <p className="text-body-medium text-on-surface-variant" data-mandatory-unavailable>
              {t('broadcast.mandatory.unavailable')}
            </p>
          )}
          {reach !== 'none' && (
            <div className="flex flex-col gap-1" data-mandatory>
              <label className="flex min-h-12 cursor-pointer items-center justify-between gap-3 rounded-small px-2 hover:bg-on-surface/8">
                <span className="text-body-large">{t('broadcast.mandatory.label')}</span>
                <input
                  type="checkbox"
                  role="switch"
                  name="mandatory"
                  checked={draft.mandatory}
                  aria-describedby={mandatoryHintId}
                  onChange={(e) => setMandatory(e.target.checked)}
                  className="size-5 shrink-0 accent-primary"
                />
              </label>
              <p id={mandatoryHintId} className="px-2 text-body-medium text-on-surface-variant">
                {t(reach === 'departments' ? 'broadcast.mandatory.hintScoped' : 'broadcast.mandatory.hint')}
              </p>
            </div>
          )}
          {options.length === 0 ? (
            <p className="text-body-large" data-no-targets>
              {t('broadcast.target.none')}
            </p>
          ) : (
            <div className="flex flex-col gap-1">
              <label htmlFor={targetId} className="text-body-medium text-on-surface-variant">
                {t('broadcast.target.label')}
              </label>
              <Select
                id={targetId}
                name="target"
                value={draft.target}
                onChange={(e) => set('target', e.target.value)}
                aria-invalid={errors.target ? true : undefined}
                aria-describedby={`${targetId}-hint`}
              >
                <option value="">{t('broadcast.target.choose')}</option>
                {options.some((o) => o.kind === 'club') && <option value={CLUB}>{t('broadcast.target.club')}</option>}
                {departmentOptions.length > 0 && (
                  <optgroup label={t('broadcast.target.departments')}>
                    {departmentOptions.map((o) => (
                      <option key={o.value} value={o.value}>
                        {o.name}
                      </option>
                    ))}
                  </optgroup>
                )}
                {groupOptions.length > 0 && (
                  <optgroup label={t('broadcast.target.groups')}>
                    {groupOptions.map((o) => (
                      <option key={o.value} value={o.value}>
                        {o.name}
                      </option>
                    ))}
                  </optgroup>
                )}
              </Select>
              <p id={`${targetId}-hint`} className={`text-body-small ${errors.target ? 'text-error' : 'text-on-surface-variant'}`}>
                {errors.target ?? t('broadcast.target.hint')}
              </p>
            </div>
          )}
          {options.length > 0 && (
            <Button type="submit" className="self-start">
              {t('broadcast.next')}
            </Button>
          )}
        </form>
      )}
      {step === 'text' && (
        <form noValidate onSubmit={toPreview} className="flex flex-col gap-4">
          <h2 id={`${targetId}-h`} ref={stepHeading} tabIndex={-1} className="text-title-large focus:outline-hidden">
            {t('broadcast.text.title')}
          </h2>
          <p className="text-body-medium text-on-surface-variant">{t('broadcast.text.to', { target: targetName })}</p>
          {mandatory && (
            <TextField
              label={t(scopedMandatory ? 'broadcast.text.basis' : 'broadcast.text.basisOptional')}
              hint={t('broadcast.text.basisHint')}
              placeholder={t('broadcast.text.basisPlaceholder')}
              name="basis"
              maxLength={MAX_BASIS}
              required={scopedMandatory}
              value={draft.basis}
              error={errors.basis}
              onChange={(e) => set('basis', e.target.value)}
              data-basis=""
            />
          )}
          <TextField
            label={t('broadcast.text.subject')}
            name="subject"
            maxLength={MAX_SUBJECT}
            value={draft.subject}
            error={errors.subject}
            onChange={(e) => set('subject', e.target.value)}
          />
          <TextAreaField
            label={t('broadcast.text.text')}
            hint={t(mandatory ? 'broadcast.text.textHintMandatory' : 'broadcast.text.textHint')}
            name="text"
            rows={10}
            maxLength={MAX_TEXT}
            value={draft.text}
            error={errors.text}
            onChange={(e) => set('text', e.target.value)}
          />
          <div className="flex flex-wrap gap-3">
            <Button type="submit" aria-disabled={busy || undefined}>
              {t('broadcast.toPreview')}
            </Button>
            <Button type="button" variant="outline" onClick={() => setStep('target')}>
              {t('broadcast.back')}
            </Button>
          </div>
        </form>
      )}
      {step === 'preview' && preview && (
        <div className="flex flex-col gap-4" data-preview>
          <h2 id={`${targetId}-h`} ref={stepHeading} tabIndex={-1} className="text-title-large focus:outline-hidden">
            {t('broadcast.preview.title')}
          </h2>
          <ul className="flex flex-col gap-1 text-body-large" data-counts>
            <li>
              {toClub
                ? t('broadcast.preview.recipientsClub', { count: preview.recipients })
                : t('broadcast.preview.recipients', { count: preview.recipients, target: targetName })}
            </li>
            <li>{t('broadcast.preview.noAddress', { count: preview.noAddress })}</li>
            <li>{t('broadcast.preview.objected', { count: preview.objected })}</li>
          </ul>
          {preview.objected > 0 && (
            <p className="text-body-large" data-objected-note>
              {t(mandatory ? 'broadcast.preview.objectedMandatory' : 'broadcast.preview.objectedNote')}
            </p>
          )}
          <div className="flex flex-col gap-2 rounded-medium border border-outline-variant p-4">
            <p className="text-title-medium break-words">{draft.subject}</p>
            <p className="text-body-medium break-words whitespace-pre-wrap">{draft.text}</p>
            <p className="text-body-small text-on-surface-variant" data-footer>
              {t('broadcast.preview.footerLabel')}
            </p>
            <p className="text-body-medium break-words whitespace-pre-wrap text-on-surface-variant" data-footer-text>
              {footer.join('\n')}
            </p>
          </div>
          {preview.recipients === 0 && <p className="text-body-large">{t('broadcast.preview.nobody')}</p>}
          <div className="flex flex-wrap gap-3">
            {preview.recipients > 0 && (
              <Hint name="broadcast.send">
                <Button onClick={() => setConfirm(true)} aria-disabled={busy || undefined}>
                  <Send aria-hidden="true" />
                  {t('broadcast.send')}
                </Button>
              </Hint>
            )}
            <Button variant="outline" onClick={() => setStep('text')}>
              {t('broadcast.back')}
            </Button>
          </div>
        </div>
      )}
      <div
        aria-live="polite"
        aria-atomic="true"
        className={`text-body-medium empty:hidden ${message && !message.ok ? 'text-error' : ''}`}
        data-message
      >
        {message?.text}
      </div>
      <Dialog open={confirm} title={t('broadcast.confirm.title')} onClose={() => setConfirm(false)} role="alertdialog">
        <p className="text-body-medium">
          {toClub
            ? t('broadcast.confirm.textClub', { count: preview?.recipients ?? 0 })
            : t(mandatory ? 'broadcast.confirm.textMandatory' : 'broadcast.confirm.text', {
                count: preview?.recipients ?? 0,
                target: targetName,
              })}
        </p>
        {mandatory && (preview?.objected ?? 0) > 0 && (
          <p className="text-body-medium" data-confirm-objected>
            {t('broadcast.confirm.objected', { count: preview?.objected ?? 0 })}
          </p>
        )}
        <div className="flex flex-wrap justify-end gap-2">
          <Button variant="ghost" onClick={() => setConfirm(false)}>
            {t('broadcast.cancel')}
          </Button>
          <Button onClick={send}>{t('broadcast.confirm.send')}</Button>
        </div>
      </Dialog>
      {dialog}
    </section>
  );
}

function RunList({ runs, onChanged }: { runs: Run[]; onChanged: () => Promise<void> }) {
  const { t, i18n } = useTranslation();
  const handleError = useApiError();
  const [cancelling, setCancelling] = useState<Run | null>(null);
  const [error, setError] = useState('');
  const [status, setStatus] = useState('');
  const [busy, setBusy] = useState('');
  const titleId = useId();
  const when = new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium', timeStyle: 'short' });

  async function cancel() {
    const run = cancelling;
    setCancelling(null);
    if (!run) return;
    setError('');
    try {
      await cancelBroadcast(run.id);
    } catch (err) {
      if (!(err instanceof ApiError && err.code === 'finished')) {
        handleError(err);
        setError(t('broadcast.runs.cancelFailed'));
      }
    }
    await onChanged();
  }

  /** Pauses or resumes a run, without asking: either is undone with the other. */
  async function toggle(run: Run) {
    if (busy) return;
    setBusy(run.id);
    setError('');
    setStatus('');
    const resume = run.pausedAt !== null;
    try {
      await (resume ? resumeBroadcast(run.id) : pauseBroadcast(run.id));
      setStatus(t(resume ? 'broadcast.runs.resumed' : 'broadcast.runs.paused'));
    } catch (err) {
      if (err instanceof ApiError && err.code === 'finished') setStatus(t('broadcast.runs.finished'));
      else {
        handleError(err);
        setError(t(resume ? 'broadcast.runs.resumeFailed' : 'broadcast.runs.pauseFailed'));
      }
    } finally {
      setBusy('');
    }
    await onChanged();
  }

  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-4">
      <h2 id={titleId} className="text-title-large">
        {t('broadcast.runs.title')}
      </h2>
      {runs.length === 0 ? (
        <p className="text-body-large text-on-surface-variant" data-no-runs>
          {t('broadcast.runs.none')}
        </p>
      ) : (
        <ul className="flex flex-col gap-3" data-runs>
          {runs.map((r) => (
            <li key={r.id} className="flex flex-col gap-2 rounded-medium border border-outline-variant p-4" data-run>
              <p className="flex items-start gap-2 text-title-medium break-words">
                <Mail aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-primary" />
                {r.target.kind === 'club' ? t('broadcast.target.club') : r.targetName || t('broadcast.runs.deletedTarget')}
              </p>
              {r.mandatory && (
                <p className="self-start rounded-small bg-tertiary-container px-3 py-1 text-label-large text-on-tertiary-container" data-run-mandatory>
                  {t('broadcast.runs.mandatory')}
                </p>
              )}
              {isOpen(r) && r.pausedAt && (
                <p className="self-start rounded-small bg-secondary-container px-3 py-1 text-label-large text-on-secondary-container" data-run-paused>
                  {t('broadcast.runs.pausedBadge')}
                </p>
              )}
              <p className="text-body-medium">
                {t(`broadcast.status.${r.status}`)} · {when.format(new Date(r.createdAt))}
              </p>
              {isOpen(r) && r.pausedAt && (
                <p className="text-body-medium text-on-surface-variant" data-run-paused-since>
                  {t('broadcast.runs.pausedSince', { time: when.format(new Date(r.pausedAt)) })}
                </p>
              )}
              <p className="text-body-medium text-on-surface-variant" data-counters>
                {t('broadcast.runs.counters', {
                  sent: r.sent,
                  recipients: r.recipients,
                  failed: r.failed,
                  objected: r.skippedObjection,
                  noAddress: r.skippedNoAddress,
                })}
              </p>
              {r.retryAt && (
                <p className="text-body-medium" data-run-retry>
                  {t('broadcast.runs.retry', { time: when.format(new Date(r.retryAt)) })}
                </p>
              )}
              {isOpen(r) && (
                <div className="flex flex-wrap gap-3">
                  <Button
                    variant="outline"
                    className={wrapButtonClass}
                    aria-disabled={busy === r.id || undefined}
                    onClick={() => void toggle(r)}
                  >
                    {r.pausedAt ? <Play aria-hidden="true" /> : <Pause aria-hidden="true" />}
                    {t(r.pausedAt ? 'broadcast.runs.resume' : 'broadcast.runs.pause')}
                  </Button>
                  <Button variant="outline" className={wrapButtonClass} onClick={() => setCancelling(r)}>
                    {t('broadcast.runs.cancel')}
                  </Button>
                </div>
              )}
            </li>
          ))}
        </ul>
      )}
      <div aria-live="polite" className="text-body-medium empty:hidden" data-runs-status>
        {status}
      </div>
      <div aria-live="assertive" className="text-body-medium text-error empty:hidden">
        {error}
      </div>
      <Dialog open={cancelling !== null} title={t('broadcast.runs.cancelTitle')} onClose={() => setCancelling(null)} role="alertdialog">
        <p className="text-body-medium">{t('broadcast.runs.cancelText')}</p>
        <div className="flex flex-wrap justify-end gap-2">
          <Button variant="ghost" onClick={() => setCancelling(null)}>
            {t('broadcast.cancel')}
          </Button>
          <Button variant="destructive" onClick={() => void cancel()}>
            {t('broadcast.runs.cancelConfirm')}
          </Button>
        </div>
      </Dialog>
    </section>
  );
}
