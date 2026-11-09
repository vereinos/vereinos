import { useCallback, useEffect, useId, useMemo, useRef, useState, type FormEvent, type ReactNode } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { CircleCheck, Info, PlugZap, TriangleAlert } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { Dialog } from '@/components/dialog';
import { HelpLink } from '@/components/help-link';
import { PageHeading } from '@/components/page-heading';
import { ReauthCancelled, useReauth } from '@/components/reauth-dialog';
import { TextField } from '@/components/text-field';
import { CLUB_PATH } from '@/lib/admin';
import {
  COUNTRY_LOCAL,
  countryOptions,
  deleteAi,
  getAi,
  saveAi,
  SAFEGUARDS,
  testAi,
  testErrorCode,
  type AiSettings,
  type AiState,
  type Safeguard,
} from '@/lib/ai';
import { ApiError } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import { helpHref } from '@/lib/help';
import { apiProblem, useApiError } from '@/lib/use-api-error';

type Load = { state: 'loading' } | { state: 'error'; forbidden: boolean } | ({ state: 'ready' } & AiState);

type Location = 'local' | 'provider';

interface Form {
  baseURL: string;
  model: string;
  tasks: string[];
  location: Location;
  /** ISO 3166 code when location is 'provider'. */
  country: string;
  recipient: string;
  safeguard: Safeguard | '';
  processorContract: boolean;
  apiKey: string;
  removeKey: boolean;
}

const EMPTY: Form = {
  baseURL: '',
  model: '',
  tasks: [],
  location: 'local',
  country: '',
  recipient: '',
  safeguard: '',
  processorContract: false,
  apiKey: '',
  removeKey: false,
};

function toForm(s: AiSettings | null, availableTasks: string[]): Form {
  // A new setup offers every task; the admin unticks what is not wanted.
  if (!s) return { ...EMPTY, tasks: availableTasks };
  const local = s.country === COUNTRY_LOCAL;
  return {
    baseURL: s.baseURL,
    model: s.model,
    tasks: s.tasks,
    location: local ? 'local' : 'provider',
    country: local ? '' : s.country,
    recipient: s.recipient,
    safeguard: s.safeguard,
    processorContract: s.processorContract,
    apiKey: '',
    removeKey: false,
  };
}

type FieldKey = 'baseURL' | 'model' | 'tasks' | 'location' | 'country' | 'recipient' | 'safeguard' | 'apiKey';

/** Form fields in the order of the page, with their input names. */
const ORDER: [FieldKey, string][] = [
  ['baseURL', 'base_url'],
  ['model', 'model'],
  ['tasks', 'tasks'],
  ['location', 'location'],
  ['country', 'country'],
  ['safeguard', 'safeguard'],
  ['recipient', 'recipient'],
  ['apiKey', 'api_key'],
];

const FIELD_CODES = ['required', 'too_long', 'invalid', 'invalid_chars', 'unknown'] as const;

/** The look of TextField's input, for the selects. */
const selectClass =
  'min-h-14 w-full rounded-extra-small border border-outline bg-transparent px-4 text-body-large text-on-surface hover:border-on-surface focus-visible:outline-2 focus-visible:outline-solid focus-visible:-outline-offset-2 focus-visible:outline-primary aria-invalid:border-error aria-invalid:focus-visible:outline-error';
const optionClass =
  'flex min-h-12 cursor-pointer items-center gap-3 rounded-small px-3 text-body-large hover:bg-on-surface/8 has-focus-visible:outline-3 has-focus-visible:outline-solid has-focus-visible:outline-ring';
const legendClass = 'mb-1 text-body-medium text-on-surface-variant';

function sameForm(a: Form, b: Form): boolean {
  return (
    a.baseURL === b.baseURL &&
    a.model === b.model &&
    a.tasks.length === b.tasks.length &&
    a.tasks.every((task) => b.tasks.includes(task)) &&
    a.location === b.location &&
    a.country === b.country &&
    a.recipient === b.recipient &&
    a.safeguard === b.safeguard &&
    a.processorContract === b.processorContract &&
    a.apiKey === b.apiKey &&
    a.removeKey === b.removeKey
  );
}

/** A note next to a field: info for hints, a warning for what blocks. */
function Note({ warning, children, ...data }: { warning?: boolean; children: ReactNode } & Record<`data-${string}`, boolean>) {
  const Icon = warning ? TriangleAlert : Info;
  return (
    <p className="flex items-start gap-2 text-body-medium" {...data}>
      <Icon aria-hidden="true" className={`mt-0.5 size-5 shrink-0 ${warning ? 'text-error' : 'text-primary'}`} />
      <span>{children}</span>
    </p>
  );
}

/**
 * Verwaltung → Verein → KI (/verwaltung/verein/ki): the AI provider of the
 * assistants, a test of the connection and removal. A settings form, not a
 * wizard. Saving, testing and removing ask for a fresh confirmation when
 * the core wants one and then repeat. The API key is only ever written.
 */
export function AdminAiPage() {
  const { t, i18n } = useTranslation();
  const handleError = useApiError();
  const { auth } = useAuth();
  const totp = auth.state === 'ready' && auth.status.account?.factors?.totp === true;
  const { withReauth, dialog } = useReauth(totp);
  const [load, setLoad] = useState<Load>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [form, setForm] = useState<Form>(EMPTY);
  const [fieldErrors, setFieldErrors] = useState<Partial<Record<FieldKey, string>>>({});
  const [saving, setSaving] = useState(false);
  const [status, setStatus] = useState('');
  const [error, setError] = useState('');
  const [confirmRemove, setConfirmRemove] = useState(false);
  const inFlight = useRef(false);
  const formRef = useRef<HTMLFormElement>(null);
  const ids = {
    location: useId(),
    country: useId(),
    safeguard: useId(),
    tasks: useId(),
  };
  const countries = useMemo(() => countryOptions(i18n.language), [i18n.language]);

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
    getAi(controller.signal).then(
      (state) => {
        if (controller.signal.aborted) return;
        setLoad({ state: 'ready', ...state });
        setForm(toForm(state.settings, state.availableTasks));
      },
      (err: unknown) => !controller.signal.aborted && setLoad(failed(err)),
    );
    return () => controller.abort();
  }, [attempt, failed]);

  function update(change: Partial<Form>, ...fields: FieldKey[]) {
    setForm((f) => ({ ...f, ...change }));
    setFieldErrors((e) => {
      const next = { ...e };
      for (const k of fields) delete next[k];
      return next;
    });
  }

  function errorText(err: unknown): string {
    if (err instanceof ApiError) {
      if (err.status === 401) {
        handleError(err);
        return '';
      }
      if (err.code === 'forbidden') return t('ai.error.forbidden');
      if (err.code === 'network') return t('ai.error.network');
    }
    return t('ai.error.generic');
  }

  function fieldText(field: string, code: string): string {
    const specific = `ai.field.${field}.${code}`;
    if (i18n.exists(specific)) return t(specific);
    return t(`ai.code.${(FIELD_CODES as readonly string[]).includes(code) ? code : 'invalid'}`);
  }

  /** Shows the field errors and moves the focus to the first one. */
  function showFieldErrors(next: Partial<Record<FieldKey, string>>) {
    setFieldErrors(next);
    setError(t('ai.error.fields'));
    const first = ORDER.find(([key]) => next[key]);
    if (first) formRef.current?.querySelector<HTMLElement>(`[name="${first[1]}"]`)?.focus();
  }

  /** API field → form field; the country of 'local' sits at the location. */
  function formField(field: string): FieldKey | undefined {
    switch (field) {
      case 'base_url':
        return 'baseURL';
      case 'api_key':
        return 'apiKey';
      case 'country':
        return form.location === 'local' ? 'location' : 'country';
      case 'model':
      case 'tasks':
      case 'recipient':
      case 'safeguard':
        return field;
    }
    return undefined;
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
        const next: Partial<Record<FieldKey, string>> = {};
        for (const [field, code] of Object.entries(err.fields)) {
          const key = formField(field);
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

  if (load.state === 'loading') {
    return (
      <div className="flex flex-col gap-6">
        <PageHeading>{t('ai.title')}</PageHeading>
        <p role="status" className="text-body-large">{t('ai.loading')}</p>
      </div>
    );
  }
  if (load.state === 'error') {
    return (
      <div className="flex flex-col gap-6">
        <PageHeading>{t('ai.title')}</PageHeading>
        <p role="alert" className="text-body-large">{t(load.forbidden ? 'ai.error.forbidden' : 'ai.error.load')}</p>
        {!load.forbidden && (
          <Button variant="outline" className="self-start" onClick={() => setAttempt((a) => a + 1)}>
            {t('ai.retry')}
          </Button>
        )}
      </div>
    );
  }

  const { settings, availableTasks, eeaCountries } = load;
  const provider = form.location === 'provider';
  const thirdCountry = provider && form.country !== '' && !eeaCountries.includes(form.country);
  const unsaved = settings !== null && !sameForm(form, toForm(settings, availableTasks));
  // A code stored through the CLI that the browser does not name stays selectable.
  const countryList =
    form.country && !countries.some((c) => c.code === form.country) ? [{ code: form.country, name: form.country }, ...countries] : countries;

  function submit(e: FormEvent) {
    e.preventDefault();
    const apiKey = form.removeKey ? null : form.apiKey === '' ? undefined : form.apiKey;
    void run(async () => {
      const saved = await withReauth(() =>
        saveAi({
          baseURL: form.baseURL.trim(),
          model: form.model.trim(),
          tasks: form.tasks,
          country: provider ? form.country : COUNTRY_LOCAL,
          recipient: provider ? form.recipient.trim() : '',
          safeguard: thirdCountry ? form.safeguard : '',
          processorContract: provider && form.processorContract,
          apiKey,
        }),
      );
      setLoad({ state: 'ready', ...saved });
      setForm(toForm(saved.settings, saved.availableTasks));
      setFieldErrors({});
      setStatus(t('ai.saved'));
    });
  }

  function remove() {
    setConfirmRemove(false);
    void run(async () => {
      await withReauth(() => deleteAi());
      setLoad({ state: 'ready', settings: null, availableTasks, eeaCountries });
      setForm(toForm(null, availableTasks));
      setFieldErrors({});
      setStatus(t('ai.removed'));
    });
  }

  function toggleTask(task: string) {
    update({ tasks: form.tasks.includes(task) ? form.tasks.filter((x) => x !== task) : [...form.tasks, task] }, 'tasks');
  }

  const describe = (id: string, key: FieldKey) => (fieldErrors[key] ? `${id}-error` : undefined);
  const fieldError = (id: string, key: FieldKey) =>
    fieldErrors[key] && (
      <p id={`${id}-error`} className="text-body-small text-error">
        {fieldErrors[key]}
      </p>
    );

  return (
    <div className="flex max-w-2xl flex-col gap-8">
      <header className="flex flex-col gap-2">
        <PageHeading>{t('ai.title')}</PageHeading>
        <p className="text-body-large text-on-surface-variant">{t('ai.intro')}</p>
        {!settings && <Note data-empty>{t('ai.empty')}</Note>}
        <HelpLink href={helpHref('ki')}>{t('ai.help.setup')}</HelpLink>
      </header>

      <form ref={formRef} noValidate onSubmit={submit} className="flex flex-col gap-4">
        <h2 className="text-title-large">{t('ai.service')}</h2>
        <TextField
          label={t('ai.baseURL')}
          hint={t('ai.baseURLHint')}
          name="base_url"
          type="url"
          autoComplete="off"
          spellCheck={false}
          maxLength={512}
          value={form.baseURL}
          error={fieldErrors.baseURL}
          onChange={(e) => update({ baseURL: e.target.value }, 'baseURL', 'apiKey')}
        />
        <TextField
          label={t('ai.model')}
          hint={t('ai.modelHint')}
          name="model"
          autoComplete="off"
          spellCheck={false}
          maxLength={200}
          value={form.model}
          error={fieldErrors.model}
          onChange={(e) => update({ model: e.target.value }, 'model')}
        />
        <div className="flex flex-col gap-2">
          <TextField
            label={t('ai.apiKey')}
            hint={settings?.apiKeySet ? t('ai.apiKeySet') : t('ai.apiKeyNotSet')}
            name="api_key"
            type="password"
            autoComplete="new-password"
            maxLength={1024}
            disabled={form.removeKey}
            value={form.apiKey}
            error={fieldErrors.apiKey}
            onChange={(e) => update({ apiKey: e.target.value }, 'apiKey')}
          />
          {settings?.apiKeySet && (
            <label className={optionClass}>
              <input
                type="checkbox"
                name="remove_key"
                checked={form.removeKey}
                onChange={(e) => update({ removeKey: e.target.checked, apiKey: '' }, 'apiKey')}
                className="size-5 shrink-0 accent-primary"
              />
              {t('ai.apiKeyRemove')}
            </label>
          )}
          {settings?.keyUnreadable && (
            <Note warning data-key-unreadable>
              {t('ai.keyUnreadable')}
            </Note>
          )}
        </div>

        <fieldset className="flex flex-col" aria-describedby={describe(ids.tasks, 'tasks')}>
          <legend className={legendClass}>{t('ai.tasks')}</legend>
          {availableTasks.map((task) => (
            <label key={task} className={optionClass}>
              <input
                type="checkbox"
                name="tasks"
                value={task}
                checked={form.tasks.includes(task)}
                onChange={() => toggleTask(task)}
                className="size-5 shrink-0 accent-primary"
              />
              {i18n.exists(`ai.task.${task}`) ? t(`ai.task.${task}`) : task}
            </label>
          ))}
          <p className="text-body-small text-on-surface-variant">{t('ai.tasksHint')}</p>
          {fieldError(ids.tasks, 'tasks')}
        </fieldset>

        <h2 className="text-title-large">{t('ai.privacy')}</h2>
        <div className="flex flex-col gap-1">
          <label htmlFor={ids.location} className="text-body-medium text-on-surface-variant">
            {t('ai.location')}
          </label>
          <select
            id={ids.location}
            name="location"
            value={form.location}
            onChange={(e) => update({ location: e.target.value as Location }, 'location', 'country', 'safeguard', 'recipient')}
            aria-invalid={fieldErrors.location ? true : undefined}
            aria-describedby={describe(ids.location, 'location')}
            className={selectClass}
          >
            <option value="local">{t('ai.locationOption.local')}</option>
            <option value="provider">{t('ai.locationOption.provider')}</option>
          </select>
          {fieldError(ids.location, 'location')}
        </div>

        {provider && (
          <>
            <div className="flex flex-col gap-1">
              <label htmlFor={ids.country} className="text-body-medium text-on-surface-variant">
                {t('ai.country')}
              </label>
              <select
                id={ids.country}
                name="country"
                value={form.country}
                onChange={(e) => update({ country: e.target.value }, 'country', 'safeguard')}
                aria-invalid={fieldErrors.country ? true : undefined}
                aria-describedby={describe(ids.country, 'country')}
                className={selectClass}
              >
                <option value="">{t('ai.choose')}</option>
                {countryList.map((c) => (
                  <option key={c.code} value={c.code}>
                    {c.name}
                  </option>
                ))}
              </select>
              {fieldError(ids.country, 'country')}
            </div>
            {thirdCountry && (
              <div className="flex flex-col gap-2" data-third-country>
                <Note>{t('ai.thirdCountry')}</Note>
                <div className="flex flex-col gap-1">
                  <label htmlFor={ids.safeguard} className="text-body-medium text-on-surface-variant">
                    {t('ai.safeguard')}
                  </label>
                  <select
                    id={ids.safeguard}
                    name="safeguard"
                    required
                    value={form.safeguard}
                    onChange={(e) => update({ safeguard: e.target.value as Safeguard | '' }, 'safeguard')}
                    aria-invalid={fieldErrors.safeguard ? true : undefined}
                    aria-describedby={describe(ids.safeguard, 'safeguard')}
                    className={selectClass}
                  >
                    <option value="">{t('ai.choose')}</option>
                    {SAFEGUARDS.map((s) => (
                      <option key={s} value={s}>
                        {t(`ai.safeguardOption.${s}`)}
                      </option>
                    ))}
                  </select>
                  {fieldError(ids.safeguard, 'safeguard')}
                </div>
                <HelpLink href={helpHref('ki', 'drittland')}>{t('ai.help.thirdCountry')}</HelpLink>
              </div>
            )}
            <TextField
              label={t('ai.recipient')}
              hint={t('ai.recipientHint')}
              name="recipient"
              autoComplete="organization"
              maxLength={200}
              value={form.recipient}
              error={fieldErrors.recipient}
              onChange={(e) => update({ recipient: e.target.value }, 'recipient')}
            />
            <div className="flex flex-col gap-2">
              <label className={optionClass}>
                <input
                  type="checkbox"
                  name="processor_contract"
                  checked={form.processorContract}
                  onChange={(e) => update({ processorContract: e.target.checked })}
                  className="size-5 shrink-0 accent-primary"
                />
                {t('ai.processorContract')}
              </label>
              {!form.processorContract && <Note data-processor-hint>{t('ai.processorContractHint')}</Note>}
            </div>
          </>
        )}

        <div aria-live="polite" className="text-body-medium empty:hidden">
          {status}
        </div>
        <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
          {error}
        </div>
        <p className="text-body-medium text-on-surface-variant">{t('ai.saveHint')}</p>
        <div className="flex flex-wrap gap-3">
          <Button type="submit" aria-disabled={saving || undefined}>
            {t('ai.save')}
          </Button>
          {settings && (
            <Button type="button" variant="outline" onClick={() => setConfirmRemove(true)} aria-disabled={saving || undefined}>
              {t('ai.remove')}
            </Button>
          )}
        </div>
      </form>

      {settings ? (
        <TestSection withReauth={withReauth} unsaved={unsaved} />
      ) : (
        <p className="text-body-medium text-on-surface-variant" data-test-later>
          {t('ai.test.afterSave')}
        </p>
      )}

      <p className="text-body-medium">
        <Link to={CLUB_PATH} className="inline-flex min-h-12 items-center text-primary underline underline-offset-4">
          {t('ai.back')}
        </Link>
      </p>

      <Dialog open={confirmRemove} title={t('ai.removeTitle')} onClose={() => setConfirmRemove(false)}>
        <p className="text-body-medium">{t('ai.removeText')}</p>
        <div className="flex flex-wrap justify-end gap-2">
          <Button variant="ghost" onClick={() => setConfirmRemove(false)}>
            {t('ai.cancel')}
          </Button>
          <Button variant="destructive" onClick={remove}>
            {t('ai.removeConfirm')}
          </Button>
        </div>
      </Dialog>
      {dialog}
    </div>
  );
}

function TestSection({
  withReauth,
  unsaved,
}: {
  withReauth: <T>(action: () => Promise<T>) => Promise<T>;
  /** The form differs from the saved setup, which the test uses. */
  unsaved: boolean;
}) {
  const { t, i18n } = useTranslation();
  const handleError = useApiError();
  const [testing, setTesting] = useState(false);
  const [result, setResult] = useState<{ ok: boolean; text: string } | null>(null);
  const [failed, setFailed] = useState(false);
  const inFlight = useRef(false);
  const titleId = useId();

  async function test() {
    if (inFlight.current) return;
    inFlight.current = true;
    setTesting(true);
    setResult(null);
    setFailed(false);
    try {
      const res = await withReauth(() => testAi());
      const seconds = (res.durationMs / 1000).toLocaleString(i18n.language, { minimumFractionDigits: 1, maximumFractionDigits: 1 });
      setResult({ ok: true, text: t('ai.test.ok', { model: res.model, seconds }) });
    } catch (err) {
      if (err instanceof ReauthCancelled) return;
      const code = testErrorCode(err);
      if (code) {
        setFailed(true);
        setResult({ ok: false, text: t(`ai.test.error.${code}`) });
      } else if (err instanceof ApiError && err.code === 'not_configured') {
        setResult({ ok: false, text: t('ai.test.notConfigured') });
      } else if (err instanceof ApiError && err.code === 'key_unreadable') {
        setResult({ ok: false, text: t('ai.test.keyUnreadable') });
      } else if (err instanceof ApiError && err.code === 'base_url_invalid') {
        setResult({ ok: false, text: t('ai.test.baseUrlInvalid') });
      } else {
        if (err instanceof ApiError && err.status === 401) handleError(err);
        setResult({ ok: false, text: t('ai.error.generic') });
      }
    } finally {
      inFlight.current = false;
      setTesting(false);
    }
  }

  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-4">
      <h2 id={titleId} className="text-title-large">
        {t('ai.test.title')}
      </h2>
      <p className="text-body-medium text-on-surface-variant">{t('ai.test.intro')}</p>
      {unsaved && <Note data-unsaved>{t('ai.test.unsaved')}</Note>}
      <Button type="button" variant="outline" className="self-start" onClick={() => void test()} aria-disabled={testing || undefined}>
        <PlugZap aria-hidden="true" />
        {testing ? t('ai.test.testing') : t('ai.test.send')}
      </Button>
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
      {failed && <HelpLink href={helpHref('ki', 'test')}>{t('ai.help.errors')}</HelpLink>}
    </section>
  );
}
