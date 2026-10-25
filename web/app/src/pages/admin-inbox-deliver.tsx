import { useEffect, useId, useRef, useState, type ChangeEvent } from 'react';
import { Link, useNavigate, useSearchParams } from 'react-router';
import { useTranslation } from 'react-i18next';
import { CircleCheck, Send } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { PageHeading } from '@/components/page-heading';
import { ReauthCancelled, useReauth } from '@/components/reauth-dialog';
import { TextField } from '@/components/text-field';
import { wrapButtonClass } from '@/components/wrap-button';
import { useAuth } from '@/lib/auth-context';
import { grantsHave, useGrants } from '@/lib/grants-context';
import {
  checkFile,
  DEFAULT_PRINT_AFTER_DAYS,
  deliverDocument,
  INBOX_ADMIN_PATH,
  KINDS,
  MAX_PRINT_AFTER_DAYS,
  MAX_TITLE_LENGTH,
  MEMBER_PARAM,
  newKey,
  previewRecipients,
  PRINT_LIST_PATH,
  protocolPath,
  readDraft,
  RETAIN_YEARS,
  uploadFilename,
  writeDraft,
  type Delivered,
  type Kind,
  type Preview,
  type Recipients,
} from '@/lib/inbox-admin';
import { getMember } from '@/lib/members';
import { RIGHT_MEMBERS_READ } from '@/lib/roles';
import { useAdminErrorText } from './admin-inbox';

/** What the inbox page says after leaving the wizard (location state). */
export interface LeaveState {
  draft: 'saved' | 'discarded';
}

type Step = 1 | 2 | 3 | 4;
type PreviewState = { state: 'loading' } | { state: 'error'; message: string } | { state: 'ready'; value: Preview };

/**
 * "Deliver document" (/verwaltung/postfach/zustellen, ?mitglied=<id> for
 * one member): 1. choose the PDF, 2. title and kind, 3. recipients with
 * retention and post after X days under "More options", 4. the summary
 * from the preview of the core, then "Deliver now". Every step has
 * "Later" (keeps the draft in this tab, not the file) and "Not now"
 * (discards it). One key per chosen file: a double click or a repeat after
 * an error delivers nothing twice.
 */
export function AdminInboxDeliverPage() {
  const { t, i18n } = useTranslation();
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const memberId = params.get(MEMBER_PARAM) ?? '';
  const grants = useGrants();
  const { auth } = useAuth();
  const totp = auth.state === 'ready' && auth.status.account?.factors?.totp === true;
  const { withReauth, dialog } = useReauth(totp);
  const errorText = useAdminErrorText();
  // A draft comes back only for the same target: a draft for all never
  // turns a delivery to one member into one to all members, nor the reverse.
  const [draft] = useState(() => {
    const d = readDraft();
    return d && d.memberId === memberId ? d : undefined;
  });

  const [step, setStep] = useState<Step>(1);
  const [file, setFile] = useState<File | null>(null);
  const [key, setKey] = useState('');
  const [title, setTitle] = useState(draft?.title ?? '');
  const [kind, setKind] = useState<Kind>(draft?.kind ?? 'invitation');
  const [all, setAll] = useState(memberId === '');
  const [retainYears, setRetainYears] = useState(draft?.retainYears ?? RETAIN_YEARS[0]);
  const [printAfterDays, setPrintAfterDays] = useState(String(draft?.printAfterDays ?? DEFAULT_PRINT_AFTER_DAYS));
  const [memberName, setMemberName] = useState('');
  const [error, setError] = useState('');
  const [preview, setPreview] = useState<PreviewState>({ state: 'loading' });
  const [previewAttempt, setPreviewAttempt] = useState(0);
  const [sending, setSending] = useState(false);
  const [sendError, setSendError] = useState('');
  const [done, setDone] = useState<Delivered | null>(null);
  const inFlight = useRef(false);
  const stepHeading = useRef<HTMLHeadingElement>(null);
  const first = useRef(true);
  const ids = { file: useId(), kind: useId(), to: useId(), retain: useId(), leaveHint: useId() };

  const to: Recipients = all || memberId === '' ? { members: 'active' } : { member: memberId };
  const days = Number(printAfterDays);
  const daysValid = /^\d{1,2}$/.test(printAfterDays) && days <= MAX_PRINT_AFTER_DAYS;

  // The name of the preselected member, if the account may read members.
  const canReadMembers = grantsHave(grants, RIGHT_MEMBERS_READ);
  useEffect(() => {
    if (!memberId || !canReadMembers) return;
    const controller = new AbortController();
    getMember(memberId, controller.signal).then(
      (m) => !controller.signal.aborted && setMemberName(`${m.givenName} ${m.familyName}`),
      () => undefined,
    );
    return () => controller.abort();
  }, [memberId, canReadMembers]);

  // A new step takes the focus to its heading, so screen readers announce it.
  useEffect(() => {
    if (first.current) {
      first.current = false;
      return;
    }
    stepHeading.current?.focus();
  }, [step, done]);

  useEffect(() => {
    if (step !== 4) return;
    const controller = new AbortController();
    setPreview({ state: 'loading' });
    previewRecipients(to, controller.signal).then(
      (value) => !controller.signal.aborted && setPreview({ state: 'ready', value }),
      (err: unknown) => !controller.signal.aborted && setPreview({ state: 'error', message: errorText(err) }),
    );
    return () => controller.abort();
    // to is a new object each render; all and memberId decide it.
  }, [step, all, memberId, errorText, previewAttempt]);

  // "Later" keeps the draft for this target; "Not now" drops it, but not a
  // draft for another target that this run did not take up.
  function leave(keep: boolean) {
    if (keep) writeDraft({ title, kind, memberId, retainYears, printAfterDays: daysValid ? days : DEFAULT_PRINT_AFTER_DAYS });
    else if (readDraft()?.memberId === memberId) writeDraft(null);
    const state: LeaveState = { draft: keep ? 'saved' : 'discarded' };
    void navigate(INBOX_ADMIN_PATH, { state });
  }

  function chooseFile(e: ChangeEvent<HTMLInputElement>) {
    const f = e.target.files?.[0] ?? null;
    setError('');
    if (!f) {
      setFile(null);
      return;
    }
    const problem = checkFile(f);
    if (problem) {
      setFile(null);
      setError(t(`inboxAdmin.deliverWizard.file.${problem}`));
      e.target.value = '';
      return;
    }
    setFile(f);
    // A new file is a new delivery: a new key.
    setKey(newKey());
  }

  function next() {
    setError('');
    if (step === 1 && !file) {
      setError(t('inboxAdmin.deliverWizard.file.required'));
      return;
    }
    if (step === 2 && !title.trim()) {
      setError(t('inboxAdmin.deliverWizard.titleRequired'));
      return;
    }
    if (step === 3 && !daysValid) {
      setError(t('inboxAdmin.deliverWizard.daysInvalid'));
      return;
    }
    setStep((s) => (s < 4 ? ((s + 1) as Step) : s));
  }

  async function send() {
    if (inFlight.current || !file) return;
    inFlight.current = true;
    setSending(true);
    setSendError('');
    try {
      const filename = uploadFilename(file.name);
      const result = await withReauth(() =>
        deliverDocument(
          { to, kind, title: { [i18n.language]: title.trim() }, filename, key, retainYears, printAfterDays: days },
          file,
        ),
      );
      writeDraft(null);
      setDone(result);
    } catch (err) {
      if (!(err instanceof ReauthCancelled)) setSendError(errorText(err));
    } finally {
      inFlight.current = false;
      setSending(false);
    }
  }

  if (done) {
    return (
      <div className="flex max-w-2xl flex-col gap-6">
        <PageHeading>{t('inboxAdmin.deliverWizard.title')}</PageHeading>
        <section
          aria-labelledby="deliver-done"
          className="flex flex-col items-start gap-3 rounded-large bg-secondary-container p-4 text-on-secondary-container"
        >
          <h2 id="deliver-done" ref={stepHeading} tabIndex={-1} className="flex items-center gap-2 text-title-large focus:outline-hidden">
            <CircleCheck aria-hidden="true" className="size-6 shrink-0" />
            {t('inboxAdmin.deliverWizard.done.title')}
          </h2>
          <p className="text-body-large">{t('inboxAdmin.deliverWizard.done.text', { digital: done.digital, print: done.print })}</p>
          {done.print > 0 && <p className="text-body-large">{t('inboxAdmin.deliverWizard.done.printHint')}</p>}
          <div className="flex max-w-full flex-wrap gap-2">
            <Button asChild className={wrapButtonClass}>
              <Link to={protocolPath(done.id)}>{t('inboxAdmin.deliverWizard.done.protocol')}</Link>
            </Button>
            {done.print > 0 && (
              <Button asChild variant="outline" className={wrapButtonClass}>
                <Link to={PRINT_LIST_PATH}>{t('inboxAdmin.deliverWizard.done.toPrintList')}</Link>
              </Button>
            )}
            <Button asChild variant="outline" className={wrapButtonClass}>
              <Link to={INBOX_ADMIN_PATH}>{t('inboxAdmin.back')}</Link>
            </Button>
          </div>
        </section>
      </div>
    );
  }

  const recipientLabel = all
    ? t('inboxAdmin.deliverWizard.to.all')
    : memberName
      ? t('inboxAdmin.deliverWizard.to.memberNamed', { name: memberName })
      : t('inboxAdmin.deliverWizard.to.member');
  const total = preview.state === 'ready' ? preview.value.digital + preview.value.noAccount + preview.value.noConsent : 0;

  return (
    <div className="flex max-w-2xl flex-col gap-6">
      <PageHeading>{t('inboxAdmin.deliverWizard.title')}</PageHeading>
      {draft && step === 1 && <p className="text-body-large">{t('inboxAdmin.deliverWizard.draftBack')}</p>}

      <section aria-labelledby="deliver-step" className="flex flex-col gap-4 rounded-large bg-surface-container-low p-4">
        <h2 id="deliver-step" ref={stepHeading} tabIndex={-1} className="text-title-large focus:outline-hidden">
          {t('inboxAdmin.deliverWizard.step', { step, title: t(`inboxAdmin.deliverWizard.steps.${step}`) })}
        </h2>

        {step === 1 && (
          <div className="flex flex-col gap-2">
            <label htmlFor={ids.file} className="text-body-large">
              {t('inboxAdmin.deliverWizard.file.label')}
            </label>
            <input
              id={ids.file}
              type="file"
              accept="application/pdf,.pdf"
              onChange={chooseFile}
              className="min-h-12 max-w-full text-body-large file:mr-3 file:min-h-12 file:rounded-full file:border file:border-outline file:bg-transparent file:px-6 file:text-label-large file:text-primary"
            />
            <p className="text-body-medium text-on-surface-variant">{t('inboxAdmin.deliverWizard.file.hint')}</p>
            {file && <p className="text-body-large wrap-anywhere">{t('inboxAdmin.deliverWizard.file.chosen', { name: file.name })}</p>}
          </div>
        )}

        {step === 2 && (
          <>
            <TextField
              label={t('inboxAdmin.deliverWizard.titleLabel')}
              hint={t('inboxAdmin.deliverWizard.titleHint')}
              name="title"
              autoComplete="off"
              maxLength={MAX_TITLE_LENGTH}
              value={title}
              onChange={(e) => setTitle(e.target.value)}
            />
            <fieldset className="flex flex-col gap-1">
              <legend className="mb-1 text-body-large">{t('inboxAdmin.deliverWizard.kindLabel')}</legend>
              {KINDS.map((k) => (
                <label key={k} className="flex min-h-12 cursor-pointer items-center gap-3">
                  <input type="radio" name={ids.kind} className="size-5 accent-primary" checked={kind === k} onChange={() => setKind(k)} />
                  {t(`inboxAdmin.kind.${k}`)}
                </label>
              ))}
            </fieldset>
          </>
        )}

        {step === 3 && (
          <>
            <fieldset className="flex flex-col gap-1">
              <legend className="mb-1 text-body-large">{t('inboxAdmin.deliverWizard.to.label')}</legend>
              <label className="flex min-h-12 cursor-pointer items-center gap-3">
                <input type="radio" name={ids.to} className="size-5 accent-primary" checked={all} onChange={() => setAll(true)} />
                {t('inboxAdmin.deliverWizard.to.all')}
              </label>
              {memberId && (
                <label className="flex min-h-12 cursor-pointer items-center gap-3">
                  <input type="radio" name={ids.to} className="size-5 accent-primary" checked={!all} onChange={() => setAll(false)} />
                  <span className="wrap-anywhere">
                    {memberName ? t('inboxAdmin.deliverWizard.to.memberNamed', { name: memberName }) : t('inboxAdmin.deliverWizard.to.member')}
                  </span>
                </label>
              )}
            </fieldset>
            {!memberId && <p className="text-body-medium text-on-surface-variant">{t('inboxAdmin.deliverWizard.to.oneMemberHint')}</p>}
            <details className="text-body-large">
              <summary className="min-h-12 cursor-pointer content-center rounded-small text-label-large focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring">
                {t('inboxAdmin.deliverWizard.more')}
              </summary>
              <div className="mt-2 flex flex-col gap-4">
                <div className="flex flex-col gap-1">
                  <label htmlFor={ids.retain} className="text-body-medium text-on-surface-variant">
                    {t('inboxAdmin.deliverWizard.retainLabel')}
                  </label>
                  <select
                    id={ids.retain}
                    value={retainYears}
                    onChange={(e) => setRetainYears(Number(e.target.value))}
                    className="min-h-14 rounded-extra-small border border-outline bg-transparent px-4 text-body-large text-on-surface focus-visible:outline-2 focus-visible:outline-solid focus-visible:-outline-offset-2 focus-visible:outline-primary"
                  >
                    {RETAIN_YEARS.map((y) => (
                      <option key={y} value={y}>
                        {t(`inboxAdmin.deliverWizard.retain.${y}`)}
                      </option>
                    ))}
                  </select>
                  <p className="text-body-small text-on-surface-variant">{t('inboxAdmin.deliverWizard.retainHint')}</p>
                </div>
                <TextField
                  label={t('inboxAdmin.deliverWizard.daysLabel')}
                  hint={t('inboxAdmin.deliverWizard.daysHint')}
                  name="print_after_days"
                  inputMode="numeric"
                  value={printAfterDays}
                  error={daysValid ? undefined : t('inboxAdmin.deliverWizard.daysInvalid')}
                  onChange={(e) => setPrintAfterDays(e.target.value.trim())}
                />
              </div>
            </details>
          </>
        )}

        {step === 4 && (
          <div className="flex flex-col gap-3">
            <dl className="grid grid-cols-1 gap-x-4 gap-y-1 text-body-large medium:grid-cols-[auto_1fr]">
              <dt className="text-on-surface-variant">{t('inboxAdmin.deliverWizard.summary.file')}</dt>
              <dd className="wrap-anywhere">{file?.name}</dd>
              <dt className="text-on-surface-variant">{t('inboxAdmin.deliverWizard.summary.title')}</dt>
              <dd className="wrap-anywhere">{title.trim()}</dd>
              <dt className="text-on-surface-variant">{t('inboxAdmin.deliverWizard.summary.kind')}</dt>
              <dd>{t(`inboxAdmin.kind.${kind}`)}</dd>
              <dt className="text-on-surface-variant">{t('inboxAdmin.deliverWizard.summary.to')}</dt>
              <dd className="wrap-anywhere">{recipientLabel}</dd>
              <dt className="text-on-surface-variant">{t('inboxAdmin.deliverWizard.summary.retain')}</dt>
              <dd>{t(`inboxAdmin.deliverWizard.retain.${retainYears}`)}</dd>
              <dt className="text-on-surface-variant">{t('inboxAdmin.deliverWizard.summary.days')}</dt>
              <dd>{t('inboxAdmin.deliverWizard.summary.daysValue', { count: days })}</dd>
            </dl>
            {preview.state === 'loading' && (
              <p role="status" className="text-body-large">
                {t('inboxAdmin.deliverWizard.preview.loading')}
              </p>
            )}
            {preview.state === 'error' && (
              <div className="flex flex-col items-start gap-2">
                <p role="alert" className="text-body-large text-error">
                  {preview.message}
                </p>
                <div className="flex max-w-full flex-wrap gap-2">
                  <Button variant="outline" className={wrapButtonClass} onClick={() => setPreviewAttempt((n) => n + 1)}>
                    {t('inboxAdmin.retry')}
                  </Button>
                  <Button variant="ghost" className={wrapButtonClass} onClick={() => setStep(3)}>
                    {t('inboxAdmin.deliverWizard.toRecipients')}
                  </Button>
                </div>
              </div>
            )}
            {preview.state === 'ready' && (
              <p className="text-title-medium" data-preview="">
                {total === 0 ? t('inboxAdmin.deliverWizard.preview.nobody') : previewText(t, preview.value)}
              </p>
            )}
            {preview.state === 'ready' && total === 0 && (
              <Button variant="outline" className={cn('self-start', wrapButtonClass)} onClick={() => setStep(3)}>
                {t('inboxAdmin.deliverWizard.toRecipients')}
              </Button>
            )}
            <p className="text-body-large">{t('inboxAdmin.deliverWizard.final')}</p>
          </div>
        )}

        <div aria-live="polite" className="text-body-medium text-error empty:hidden">
          {step === 4 ? sendError : error}
        </div>

        <div className="flex max-w-full flex-wrap gap-2">
          {step > 1 && (
            <Button variant="outline" className={wrapButtonClass} onClick={() => setStep((s) => (s - 1) as Step)}>
              {t('inboxAdmin.deliverWizard.back')}
            </Button>
          )}
          {step < 4 ? (
            <Button className={wrapButtonClass} onClick={next}>
              {t('inboxAdmin.deliverWizard.next')}
            </Button>
          ) : (
            preview.state === 'ready' &&
            total > 0 && (
              <Button className={wrapButtonClass} aria-disabled={sending || undefined} onClick={() => void send()}>
                <Send aria-hidden="true" />
                {sending ? t('inboxAdmin.deliverWizard.sending') : t('inboxAdmin.deliverWizard.send')}
              </Button>
            )
          )}
        </div>
        <div role="status" className="sr-only">
          {sending ? t('inboxAdmin.deliverWizard.sending') : ''}
        </div>
        <div className="flex flex-col gap-2 border-t border-outline-variant pt-3">
          <div className="flex max-w-full flex-wrap gap-2">
            <Button variant="ghost" className={wrapButtonClass} aria-describedby={ids.leaveHint} onClick={() => leave(true)}>
              {t('inboxAdmin.deliverWizard.later')}
            </Button>
            <Button variant="ghost" className={wrapButtonClass} aria-describedby={ids.leaveHint} onClick={() => leave(false)}>
              {t('inboxAdmin.deliverWizard.notNow')}
            </Button>
          </div>
          <div id={ids.leaveHint} className="flex flex-col gap-1 text-body-medium text-on-surface-variant">
            <p>{t('inboxAdmin.deliverWizard.laterHint')}</p>
            <p>{t('inboxAdmin.deliverWizard.notNowHint')}</p>
          </div>
        </div>
      </section>
      {dialog}
    </div>
  );
}

/** "12 get it digitally, 5 by post (3 without account, 2 without consent)". */
function previewText(t: (key: string, o?: Record<string, unknown>) => string, p: Preview): string {
  const post = p.noAccount + p.noConsent;
  const digital = t('inboxAdmin.deliverWizard.preview.digital', { count: p.digital });
  if (post === 0) return digital;
  return t('inboxAdmin.deliverWizard.preview.withPost', {
    digital,
    post: t('inboxAdmin.deliverWizard.preview.post', { count: post }),
    noAccount: p.noAccount,
    noConsent: p.noConsent,
  });
}
