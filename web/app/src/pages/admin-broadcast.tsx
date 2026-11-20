import { useCallback, useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Info, Mail, Send } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { Dialog } from '@/components/dialog';
import { HelpLink } from '@/components/help-link';
import { PageHeading } from '@/components/page-heading';
import { ReauthCancelled, useReauth } from '@/components/reauth-dialog';
import { TextAreaField, TextField } from '@/components/text-field';
import { sourceLanguage } from '@/i18n';
import { ApiError } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import {
  cancelBroadcast,
  getTargets,
  isOpen,
  listBroadcasts,
  loadIntro,
  MAX_SUBJECT,
  MAX_TEXT,
  previewBroadcast,
  saveIntro,
  sendBroadcast,
  type Preview,
  type Run,
  type Target,
  type Targets,
} from '@/lib/broadcast';
import { getClub, RIGHT_CLUB_WRITE } from '@/lib/club';
import { grantsHave, useGrants } from '@/lib/grants-context';
import { helpHref } from '@/lib/help';
import { MAIL_PATH } from '@/lib/mail';
import { useApiError } from '@/lib/use-api-error';

type Load =
  | { state: 'loading' }
  | { state: 'error'; forbidden: boolean }
  | { state: 'ready'; targets: Targets; runs: Run[] };

type Step = 'target' | 'text' | 'preview';

interface Draft {
  /** "department:<id>" or "group:<id>"; "" while none is chosen. */
  target: string;
  subject: string;
  text: string;
}

const EMPTY: Draft = { target: '', subject: '', text: '' };

function parseTarget(value: string): Target | null {
  const [kind, id] = value.split(':', 2);
  if ((kind !== 'department' && kind !== 'group') || !id) return null;
  return { kind, id };
}

/** The look of TextField's input, for the select. */
const selectClass =
  'min-h-14 w-full rounded-extra-small border border-outline bg-transparent px-4 text-body-large text-on-surface hover:border-on-surface focus-visible:outline-2 focus-visible:outline-solid focus-visible:-outline-offset-2 focus-visible:outline-primary aria-invalid:border-error aria-invalid:focus-visible:outline-error';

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

  const options = [
    ...targets.departments.map((d) => ({ value: `department:${d.id}`, name: d.name, kind: 'department' as const })),
    ...targets.groups.map((g) => ({ value: `group:${g.id}`, name: g.name, kind: 'group' as const })),
  ];
  const targetName = options.find((o) => o.value === draft.target)?.name ?? '';

  function set<K extends keyof Draft>(key: K, value: Draft[K]) {
    setDraft((d) => ({ ...d, [key]: value }));
    setErrors((e) => ({ ...e, [key]: undefined }));
  }

  function errorText(err: unknown): string {
    if (err instanceof ApiError) {
      if (err.status === 401) {
        handleError(err);
        return '';
      }
      const known = ['not_found', 'rate_limited', 'no_recipients', 'not_configured', 'password_missing', 'forbidden', 'network'];
      if (err.code === 'rate_limited' && ['recipients', 'per_day', 'queued'].includes(err.fields.limit ?? '')) {
        return t(`broadcast.error.limit.${err.fields.limit}`);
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
          if (field === 'subject' || field === 'text') next[field] = t(`broadcast.field.${code}`, t('broadcast.field.invalid'));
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
    if (!parseTarget(draft.target)) {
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
    if (Object.keys(next).length > 0) {
      setErrors(next);
      return;
    }
    const target = parseTarget(draft.target);
    if (!target) return;
    void run(async () => {
      setPreview(await previewBroadcast(target));
      setStep('preview');
    });
  }

  function send() {
    setConfirm(false);
    const target = parseTarget(draft.target);
    if (!target) return;
    void run(async () => {
      await withReauth(() => sendBroadcast({ target, subject: draft.subject, text: draft.text, lang }));
      setDraft(EMPTY);
      setPreview(null);
      setStep('target');
      setMessage({ ok: true, text: t('broadcast.sent') });
      await onSent();
    });
  }

  const stepNumber = { target: 1, text: 2, preview: 3 }[step];
  const footer = [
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
          {options.length === 0 ? (
            <p className="text-body-large" data-no-targets>
              {t('broadcast.target.none')}
            </p>
          ) : (
            <div className="flex flex-col gap-1">
              <label htmlFor={targetId} className="text-body-medium text-on-surface-variant">
                {t('broadcast.target.label')}
              </label>
              <select
                id={targetId}
                name="target"
                value={draft.target}
                onChange={(e) => set('target', e.target.value)}
                aria-invalid={errors.target ? true : undefined}
                aria-describedby={`${targetId}-hint`}
                className={selectClass}
              >
                <option value="">{t('broadcast.target.choose')}</option>
                {targets.departments.length > 0 && (
                  <optgroup label={t('broadcast.target.departments')}>
                    {options
                      .filter((o) => o.kind === 'department')
                      .map((o) => (
                        <option key={o.value} value={o.value}>
                          {o.name}
                        </option>
                      ))}
                  </optgroup>
                )}
                {targets.groups.length > 0 && (
                  <optgroup label={t('broadcast.target.groups')}>
                    {options
                      .filter((o) => o.kind === 'group')
                      .map((o) => (
                        <option key={o.value} value={o.value}>
                          {o.name}
                        </option>
                      ))}
                  </optgroup>
                )}
              </select>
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
            hint={t('broadcast.text.textHint')}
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
            <li>{t('broadcast.preview.recipients', { count: preview.recipients, target: targetName })}</li>
            <li>{t('broadcast.preview.noAddress', { count: preview.noAddress })}</li>
            <li>{t('broadcast.preview.objected', { count: preview.objected })}</li>
          </ul>
          {preview.objected > 0 && <p className="text-body-large">{t('broadcast.preview.objectedNote')}</p>}
          <div className="flex flex-col gap-2 rounded-medium border border-outline-variant p-4">
            <p className="text-title-medium break-words">{draft.subject}</p>
            <p className="text-body-medium break-words whitespace-pre-wrap">{draft.text}</p>
            <p className="text-body-small text-on-surface-variant" data-footer>
              {t('broadcast.preview.footerLabel')}
            </p>
            <p className="text-body-medium whitespace-pre-wrap text-on-surface-variant">{footer.join('\n')}</p>
          </div>
          {preview.recipients === 0 && <p className="text-body-large">{t('broadcast.preview.nobody')}</p>}
          <div className="flex flex-wrap gap-3">
            {preview.recipients > 0 && (
              <Button onClick={() => setConfirm(true)} aria-disabled={busy || undefined}>
                <Send aria-hidden="true" />
                {t('broadcast.send')}
              </Button>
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
          {t('broadcast.confirm.text', { count: preview?.recipients ?? 0, target: targetName })}
        </p>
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
                {r.targetName || t('broadcast.runs.deletedTarget')}
              </p>
              <p className="text-body-medium">
                {t(`broadcast.status.${r.status}`)} · {when.format(new Date(r.createdAt))}
              </p>
              <p className="text-body-medium text-on-surface-variant" data-counters>
                {t('broadcast.runs.counters', {
                  sent: r.sent,
                  recipients: r.recipients,
                  failed: r.failed,
                  objected: r.skippedObjection,
                  noAddress: r.skippedNoAddress,
                })}
              </p>
              {isOpen(r) && (
                <Button variant="outline" className="self-start" onClick={() => setCancelling(r)}>
                  {t('broadcast.runs.cancel')}
                </Button>
              )}
            </li>
          ))}
        </ul>
      )}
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
