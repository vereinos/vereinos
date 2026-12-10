import { useCallback, useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { CircleCheck, Info, Send, TriangleAlert } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { Select } from '@vereinos/ui/components/select';
import { Dialog } from '@/components/dialog';
import { HelpLink } from '@/components/help-link';
import { Hint } from '@/components/hint';
import { PageHeading } from '@/components/page-heading';
import { ReauthCancelled, useReauth } from '@/components/reauth-dialog';
import { TextField } from '@/components/text-field';
import { sourceLanguage, type SourceLanguage } from '@/i18n';
import { CLUB_PATH } from '@/lib/admin';
import { ApiError } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import { helpHref } from '@/lib/help';
import {
  DEFAULT_PER_HOUR,
  DEFAULT_PER_MINUTE,
  DEFAULT_PORTS,
  deleteMail,
  MAX_PER_HOUR,
  MAX_PER_MINUTE,
  getMail,
  saveMail,
  SECURITIES,
  sendErrorCode,
  sendTestMail,
  type MailSettings,
  type Security,
} from '@/lib/mail';
import { MAIL_PRESETS, presetFor } from '@/lib/mail-presets';
import { apiProblem, useApiError } from '@/lib/use-api-error';

type Load = { state: 'loading' } | { state: 'error'; forbidden: boolean } | { state: 'ready'; settings: MailSettings | null };

interface Form {
  host: string;
  port: string;
  security: Security;
  username: string;
  password: string;
  senderName: string;
  senderAddress: string;
  perMinute: string;
  perHour: string;
}

const EMPTY: Form = {
  host: '',
  port: String(DEFAULT_PORTS.starttls),
  security: 'starttls',
  username: '',
  password: '',
  senderName: '',
  senderAddress: '',
  perMinute: String(DEFAULT_PER_MINUTE),
  perHour: String(DEFAULT_PER_HOUR),
};

function toForm(s: MailSettings | null): Form {
  if (!s) return EMPTY;
  return {
    host: s.host,
    port: String(s.port),
    security: s.security,
    username: s.username,
    password: '',
    senderName: s.senderName,
    senderAddress: s.senderAddress,
    perMinute: String(s.perMinute),
    perHour: String(s.perHour),
  };
}

/** API field → form field. */
const FIELD: Record<string, keyof Form> = {
  host: 'host',
  port: 'port',
  security: 'security',
  username: 'username',
  password: 'password',
  sender_name: 'senderName',
  sender_address: 'senderAddress',
  per_minute: 'perMinute',
  per_hour: 'perHour',
};

/** Form fields in the order of the page, with their input names. */
const ORDER: [keyof Form, string][] = [
  ['host', 'host'],
  ['security', 'security'],
  ['port', 'port'],
  ['username', 'username'],
  ['password', 'password'],
  ['senderName', 'sender_name'],
  ['senderAddress', 'sender_address'],
  ['perMinute', 'per_minute'],
  ['perHour', 'per_hour'],
];

/** The fields under "Advanced", which opens when one of them has an error. */
const ADVANCED: (keyof Form)[] = ['perMinute', 'perHour'];

/** A whole number from min to max, or undefined. */
function wholeIn(value: string, min: number, max: number): number | undefined {
  if (!/^\d{1,4}$/.test(value)) return undefined;
  const n = Number(value);
  return n >= min && n <= max ? n : undefined;
}

const FIELD_CODES = ['required', 'too_long', 'invalid', 'invalid_chars'] as const;

function sameForm(a: Form, b: Form): boolean {
  return ORDER.every(([key]) => a[key] === b[key]);
}

/**
 * Verwaltung → Verein → E-Mail (/verwaltung/verein/e-mail): the mailbox the
 * core sends through, and a test mail. Saving, removing and the test mail
 * ask for a fresh confirmation when the core wants one and then repeat.
 */
export function AdminMailPage() {
  const { t, i18n } = useTranslation();
  const handleError = useApiError();
  const { auth } = useAuth();
  const totp = auth.state === 'ready' && auth.status.account?.factors?.totp === true;
  const { withReauth, dialog } = useReauth(totp);
  const [load, setLoad] = useState<Load>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [form, setForm] = useState<Form>(EMPTY);
  const [fieldErrors, setFieldErrors] = useState<Partial<Record<keyof Form, string>>>({});
  const [saving, setSaving] = useState(false);
  const [status, setStatus] = useState('');
  const [error, setError] = useState('');
  const [confirmRemove, setConfirmRemove] = useState(false);
  const [advanced, setAdvanced] = useState(false);
  const inFlight = useRef(false);
  const formRef = useRef<HTMLFormElement>(null);
  const securityId = useId();
  const presetId = useId();

  const failed = useCallback(
    (err: unknown): Load => {
      const problem = handleError(err);
      return { state: 'error', forbidden: problem === 'forbidden' };
    },
    [handleError],
  );

  useEffect(() => {
    const controller = new AbortController();
    setLoad({ state: 'loading' });
    getMail(controller.signal).then(
      (settings) => {
        if (controller.signal.aborted) return;
        setLoad({ state: 'ready', settings });
        setForm(toForm(settings));
      },
      (err: unknown) => !controller.signal.aborted && setLoad(failed(err)),
    );
    return () => controller.abort();
  }, [attempt, failed]);

  const set = (key: keyof Form) => (value: string) => {
    setForm((f) => ({ ...f, [key]: value }));
    setFieldErrors((e) => ({ ...e, [key]: undefined }));
  };

  /** Fills both pace fields from a preset; "" (own values) leaves them. */
  function choosePreset(id: string) {
    const p = MAIL_PRESETS.find((x) => x.id === id);
    if (!p) return;
    setForm((f) => ({ ...f, perMinute: String(p.perMinute), perHour: String(p.perHour) }));
    setFieldErrors((e) => ({ ...e, perMinute: undefined, perHour: undefined }));
  }

  function changeSecurity(security: Security) {
    // Suggest the usual port unless the admin typed another one.
    setForm((f) => ({
      ...f,
      security,
      port: f.port === '' || f.port === String(DEFAULT_PORTS[f.security]) ? String(DEFAULT_PORTS[security]) : f.port,
    }));
  }

  function errorText(err: unknown): string {
    if (err instanceof ApiError) {
      if (err.status === 401) {
        handleError(err);
        return '';
      }
      if (err.code === 'forbidden') return t('mail.error.forbidden');
      if (err.code === 'network') return t('mail.error.network');
    }
    return t('mail.error.generic');
  }

  function fieldText(field: string, code: string): string {
    const specific = `mail.field.${field}.${code}`;
    if (i18n.exists(specific)) return t(specific);
    return t(`mail.code.${(FIELD_CODES as readonly string[]).includes(code) ? code : 'invalid'}`);
  }

  /** Shows the field errors and moves the focus to the first one. */
  function showFieldErrors(next: Partial<Record<keyof Form, string>>) {
    setFieldErrors(next);
    setError(t('mail.error.fields'));
    if (ADVANCED.some((key) => next[key])) {
      // Open it now, so the focus below can reach the field.
      const details = formRef.current?.querySelector<HTMLDetailsElement>('details[data-advanced]');
      if (details) details.open = true;
      setAdvanced(true);
    }
    const first = ORDER.find(([key]) => next[key]);
    if (first) formRef.current?.querySelector<HTMLElement>(`[name="${first[1]}"]`)?.focus();
  }

  async function run(action: () => Promise<void>) {
    if (inFlight.current) return;
    inFlight.current = true;
    setSaving(true);
    setStatus('');
    setError('');
    try {
      await action();
    } catch (err) {
      if (err instanceof ReauthCancelled) return;
      if (apiProblem(err) === 'invalid' && err instanceof ApiError) {
        const next: Partial<Record<keyof Form, string>> = {};
        for (const [field, code] of Object.entries(err.fields)) {
          const key = FIELD[field];
          if (key) next[key] = fieldText(field, code);
        }
        showFieldErrors(next);
        return;
      }
      setError(errorText(err));
    } finally {
      inFlight.current = false;
      setSaving(false);
    }
  }

  function submit(e: FormEvent) {
    e.preventDefault();
    const port = Number(form.port);
    if (!/^\d{1,5}$/.test(form.port) || port < 1 || port > 65535) {
      showFieldErrors({ port: t('mail.field.port.invalid') });
      return;
    }
    const perMinute = wholeIn(form.perMinute, 1, MAX_PER_MINUTE);
    const perHour = wholeIn(form.perHour, 0, MAX_PER_HOUR);
    if (perMinute === undefined || perHour === undefined) {
      showFieldErrors({
        perMinute: perMinute === undefined ? t('mail.field.per_minute.invalid') : undefined,
        perHour: perHour === undefined ? t('mail.field.per_hour.invalid') : undefined,
      });
      return;
    }
    void run(async () => {
      const saved = await withReauth(() =>
        saveMail({
          host: form.host.trim(),
          port,
          security: form.security,
          username: form.username.trim(),
          password: form.password === '' ? undefined : form.password,
          senderName: form.senderName.trim(),
          senderAddress: form.senderAddress.trim(),
          perMinute,
          perHour,
        }),
      );
      setLoad({ state: 'ready', settings: saved });
      setForm(toForm(saved));
      setFieldErrors({});
      setStatus(t('mail.saved'));
    });
  }

  function remove() {
    setConfirmRemove(false);
    void run(async () => {
      await withReauth(() => deleteMail());
      setLoad({ state: 'ready', settings: null });
      setForm(EMPTY);
      setFieldErrors({});
      setStatus(t('mail.removed'));
    });
  }

  if (load.state === 'loading') {
    return (
      <div className="flex flex-col gap-6">
        <PageHeading>{t('mail.title')}</PageHeading>
        <p role="status" className="text-body-large">{t('mail.loading')}</p>
      </div>
    );
  }
  if (load.state === 'error') {
    return (
      <div className="flex flex-col gap-6">
        <PageHeading>{t('mail.title')}</PageHeading>
        <p role="alert" className="text-body-large">{t(load.forbidden ? 'mail.error.forbidden' : 'mail.error.load')}</p>
        {!load.forbidden && (
          <Button variant="outline" className="self-start" onClick={() => setAttempt((a) => a + 1)}>
            {t('mail.retry')}
          </Button>
        )}
      </div>
    );
  }

  const settings = load.settings;
  const unsaved = settings !== null && !sameForm(form, toForm(settings));
  const securityErrorId = `${securityId}-error`;
  const preset = presetFor(form.perMinute, form.perHour);
  return (
    <div className="flex max-w-2xl flex-col gap-8">
      <header className="flex flex-col gap-2">
        <PageHeading>{t('mail.title')}</PageHeading>
        <p className="text-body-large text-on-surface-variant">{t('mail.intro')}</p>
        {!settings && (
          <p className="flex items-start gap-2 text-body-large" data-empty>
            <Info aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-primary" />
            {t('mail.empty')}
          </p>
        )}
        <HelpLink href={helpHref('e-mail', 'anbieter')}>{t('mail.help.providers')}</HelpLink>
      </header>

      <form ref={formRef} noValidate onSubmit={submit} className="flex flex-col gap-4">
        <h2 className="text-title-large">{t('mail.server')}</h2>
        <TextField
          label={t('mail.host')}
          hint={t('mail.hostHint')}
          name="host"
          autoComplete="off"
          spellCheck={false}
          maxLength={253}
          value={form.host}
          error={fieldErrors.host}
          onChange={(e) => set('host')(e.target.value)}
        />
        <div className="flex flex-col gap-1">
          <label htmlFor={securityId} className="text-body-medium text-on-surface-variant">
            {t('mail.security')}
          </label>
          <Select
            id={securityId}
            name="security"
            value={form.security}
            onChange={(e) => changeSecurity(e.target.value as Security)}
            aria-invalid={fieldErrors.security ? true : undefined}
            aria-describedby={fieldErrors.security ? securityErrorId : undefined}
          >
            {SECURITIES.map((s) => (
              <option key={s} value={s}>
                {t(`mail.securityOption.${s}`)}
              </option>
            ))}
          </Select>
          {fieldErrors.security && (
            <p id={securityErrorId} className="text-body-small text-error">
              {fieldErrors.security}
            </p>
          )}
        </div>
        <HelpLink href={helpHref('e-mail', 'verschluesselung')}>{t('mail.help.encryption')}</HelpLink>
        <TextField
          label={t('mail.port')}
          name="port"
          inputMode="numeric"
          maxLength={5}
          value={form.port}
          error={fieldErrors.port}
          onChange={(e) => set('port')(e.target.value.trim())}
        />
        <TextField
          label={t('mail.username')}
          hint={t('mail.usernameHint')}
          name="username"
          autoComplete="off"
          spellCheck={false}
          maxLength={254}
          value={form.username}
          error={fieldErrors.username}
          onChange={(e) => set('username')(e.target.value)}
        />
        <TextField
          label={t('mail.password')}
          hint={settings?.passwordSet ? t('mail.passwordSet') : t('mail.passwordNotSet')}
          name="password"
          type="password"
          autoComplete="new-password"
          maxLength={1024}
          value={form.password}
          error={fieldErrors.password}
          onChange={(e) => set('password')(e.target.value)}
        />
        {settings?.passwordSet && (
          <p className="flex items-center gap-2 text-body-medium" data-password-set>
            <CircleCheck aria-hidden="true" className="size-5 text-primary" />
            {t('mail.passwordSetBadge')}
          </p>
        )}
        <h2 className="text-title-large">{t('mail.sender')}</h2>
        <TextField
          label={t('mail.senderName')}
          hint={t('mail.senderNameHint')}
          name="sender_name"
          maxLength={100}
          value={form.senderName}
          error={fieldErrors.senderName}
          onChange={(e) => set('senderName')(e.target.value)}
        />
        <TextField
          label={t('mail.senderAddress')}
          name="sender_address"
          type="email"
          autoComplete="off"
          spellCheck={false}
          maxLength={254}
          value={form.senderAddress}
          error={fieldErrors.senderAddress}
          onChange={(e) => set('senderAddress')(e.target.value)}
        />
        <details
          open={advanced}
          onToggle={(e) => setAdvanced(e.currentTarget.open)}
          className="rounded-medium bg-surface-container-low"
          data-advanced=""
        >
          <summary className="min-h-12 cursor-pointer content-center rounded-medium px-4 text-label-large text-primary focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring">
            {t('mail.advanced.title')}
          </summary>
          <div className="flex flex-col gap-4 px-4 pb-4">
            <p className="text-body-medium text-on-surface-variant">{t('mail.advanced.intro')}</p>
            <div className="flex flex-col gap-1">
              <label htmlFor={presetId} className="text-body-medium text-on-surface-variant">
                {t('mail.advanced.preset.label')}
              </label>
              <Select
                id={presetId}
                name="preset"
                value={preset?.id ?? ''}
                onChange={(e) => choosePreset(e.target.value)}
                aria-describedby={`${presetId}-hint`}
              >
                <option value="">{t('mail.advanced.preset.custom')}</option>
                {MAIL_PRESETS.map((p) => (
                  <option key={p.id} value={p.id}>
                    {t(`mail.advanced.preset.${p.id}`)}
                  </option>
                ))}
              </Select>
              <p id={`${presetId}-hint`} className="text-body-small text-on-surface-variant">
                {t('mail.advanced.preset.hint')}
              </p>
            </div>
            <TextField
              label={t('mail.advanced.perMinute')}
              hint={t('mail.advanced.perMinuteHint')}
              name="per_minute"
              inputMode="numeric"
              maxLength={2}
              value={form.perMinute}
              error={fieldErrors.perMinute}
              onChange={(e) => set('perMinute')(e.target.value.trim())}
            />
            <TextField
              label={t('mail.advanced.perHour')}
              hint={t('mail.advanced.perHourHint')}
              name="per_hour"
              inputMode="numeric"
              maxLength={4}
              value={form.perHour}
              error={fieldErrors.perHour}
              onChange={(e) => set('perHour')(e.target.value.trim())}
            />
          </div>
        </details>
        <div aria-live="polite" className="text-body-medium empty:hidden">
          {status}
        </div>
        <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
          {error}
        </div>
        <p className="text-body-medium text-on-surface-variant">{t('mail.saveHint')}</p>
        <div className="flex flex-wrap gap-3">
          <Button type="submit" aria-disabled={saving || undefined}>
            {t('mail.save')}
          </Button>
          {settings && (
            <Hint name="mail.remove">
              <Button type="button" variant="outline" onClick={() => setConfirmRemove(true)} aria-disabled={saving || undefined}>
                {t('mail.remove')}
              </Button>
            </Hint>
          )}
        </div>
      </form>

      {settings ? (
        <TestSection language={sourceLanguage(i18n.language)} withReauth={withReauth} unsaved={unsaved} />
      ) : (
        <p className="text-body-medium text-on-surface-variant" data-test-later>
          {t('mail.test.afterSave')}
        </p>
      )}

      <p className="text-body-medium">
        <Link to={CLUB_PATH} className="inline-flex min-h-12 items-center text-primary underline underline-offset-4">
          {t('mail.back')}
        </Link>
      </p>

      <Dialog open={confirmRemove} title={t('mail.removeTitle')} onClose={() => setConfirmRemove(false)}>
        <p className="text-body-medium">{t('mail.removeText')}</p>
        <div className="flex flex-wrap justify-end gap-2">
          <Button variant="ghost" onClick={() => setConfirmRemove(false)}>
            {t('mail.cancel')}
          </Button>
          <Button variant="destructive" onClick={remove}>
            {t('mail.removeConfirm')}
          </Button>
        </div>
      </Dialog>
      {dialog}
    </div>
  );
}

function TestSection({
  language,
  withReauth,
  unsaved,
}: {
  language: SourceLanguage;
  withReauth: <T>(action: () => Promise<T>) => Promise<T>;
  /** The form differs from the saved settings, which the test uses. */
  unsaved: boolean;
}) {
  const { t } = useTranslation();
  const handleError = useApiError();
  const [to, setTo] = useState('');
  const [sending, setSending] = useState(false);
  const [result, setResult] = useState<{ ok: boolean; text: string } | null>(null);
  const [failedCode, setFailedCode] = useState<string | undefined>();
  const inFlight = useRef(false);
  const titleId = useId();

  async function send(e: FormEvent) {
    e.preventDefault();
    if (inFlight.current) return;
    if (!to.trim()) {
      setResult({ ok: false, text: t('mail.test.required') });
      return;
    }
    inFlight.current = true;
    setSending(true);
    setResult(null);
    setFailedCode(undefined);
    try {
      await withReauth(() => sendTestMail(to.trim(), language));
      setResult({ ok: true, text: t('mail.test.sent') });
    } catch (err) {
      if (err instanceof ReauthCancelled) return;
      const code = sendErrorCode(err);
      if (code) {
        setFailedCode(code);
        setResult({ ok: false, text: t(`mail.test.error.${code}`) });
      } else if (err instanceof ApiError && err.status === 429) {
        setResult({ ok: false, text: t('mail.test.rateLimited') });
      } else if (err instanceof ApiError && err.code === 'not_configured') {
        setResult({ ok: false, text: t('mail.test.notConfigured') });
      } else if (err instanceof ApiError && err.code === 'password_missing') {
        setResult({ ok: false, text: t('mail.test.passwordMissing') });
      } else if (err instanceof ApiError && err.status === 400) {
        setResult({ ok: false, text: t('mail.test.invalidAddress') });
      } else {
        if (err instanceof ApiError && err.status === 401) handleError(err);
        setResult({ ok: false, text: t('mail.error.generic') });
      }
    } finally {
      inFlight.current = false;
      setSending(false);
    }
  }

  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-4">
      <h2 id={titleId} className="text-title-large">
        {t('mail.test.title')}
      </h2>
      <p className="text-body-medium text-on-surface-variant">{t('mail.test.intro')}</p>
      {unsaved && (
        <p className="flex items-start gap-2 text-body-medium" data-unsaved>
          <Info aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-primary" />
          {t('mail.test.unsaved')}
        </p>
      )}
      <form noValidate onSubmit={send} className="flex flex-col gap-4">
        <TextField
          label={t('mail.test.to')}
          name="to"
          type="email"
          autoComplete="email"
          spellCheck={false}
          maxLength={254}
          value={to}
          onChange={(e) => setTo(e.target.value)}
        />
        <Button type="submit" variant="outline" className="self-start" aria-disabled={sending || undefined}>
          <Send aria-hidden="true" />
          {sending ? t('mail.test.sending') : t('mail.test.send')}
        </Button>
      </form>
      <div
        aria-live="polite"
        aria-atomic="true"
        className={`flex items-start gap-2 text-body-medium ${result?.ok === false ? 'text-error' : ''}`}
        data-test-result
      >
        {result &&
          (result.ok ? (
            <CircleCheck aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-primary" />
          ) : (
            <TriangleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
          ))}
        {result && <span>{result.text}</span>}
      </div>
      {failedCode && <HelpLink href={helpHref('e-mail', 'fehler')}>{t('mail.help.errors')}</HelpLink>}
      <HelpLink href={helpHref('e-mail', 'test')}>{t('mail.help.test')}</HelpLink>
    </section>
  );
}
