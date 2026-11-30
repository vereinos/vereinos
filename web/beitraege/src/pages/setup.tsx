import { useQueryClient } from '@tanstack/react-query';
import { Check, CircleDashed } from 'lucide-react';
import { type FormEvent, useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate, useSearchParams } from 'react-router';
import { Alert, AlertDescription, AlertTitle } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { SetupWizard } from '@vereinos/ui/components/setup-wizard';
import { Textarea } from '@vereinos/ui/components/textarea';
import { keys, useCoreClub, useFeeTypes, useSettings, useSetup } from '@/api/hooks';
import { Field } from '@/components/field';
import { HelpLink } from '@/components/page';
import { ChangeError, ErrorView, Loading, NoAccessPage } from '@/components/states';
import { api, ApiError } from '@/lib/api';
import { formatCents } from '@/lib/money';
import { usePermissions } from '@/lib/rights';
import {
  CREDITOR_ADDRESS_LINES,
  CREDITOR_ADDRESS_MAX,
  CREDITOR_NAME_MAX,
  creditorProblems,
  LEAD_DAYS,
  normalIBAN,
  parseWhole,
  PRENOTICE_DAYS,
  PRENOTICE_USUAL,
  SETUP_STEPS,
  SETUP_PARTS,
  type SetupClosed,
  type SetupClosing,
  stepOf,
  suggestPrefix,
  validPrefix,
} from '@/lib/setup';
import { useTitle } from '@/lib/title';
import { PRORATIONS, type CoreClub, type Creditor, type Proration, type Settings, type SettingsInput, type SetupInfo } from '@/types';

/** The page /einrichten: the setup wizard, only with beitraege.einrichten. */
export function SetupPage() {
  const { t } = useTranslation();
  const may = usePermissions();
  if (!may.setup) return <NoAccessPage text={t('setup.noAccess')} />;
  return <SetupLoader />;
}

function SetupLoader() {
  const settings = useSettings();
  const setup = useSetup();
  if (settings.isPending || setup.isPending) return <Loading />;
  if (settings.isError) return <ErrorView error={settings.error} retry={() => void settings.refetch()} />;
  if (setup.isError) return <ErrorView error={setup.error} retry={() => void setup.refetch()} />;
  return <Wizard settings={settings.data} setup={setup.data} />;
}


type Call = { (): Promise<unknown> };

/**
 * The wizard in five steps (settings, fee rates, creditor, prefix of the
 * mandate references, summary); the step stands in ?step=n. "Weiter"
 * saves the settings and the prefix, and the creditor when its form is
 * filled; "Später", "Jetzt nicht" and "Fertig" set the state of the
 * wizard and lead to the Sollliste.
 */
function Wizard({ settings, setup }: { settings: Settings; setup: SetupInfo }) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const qc = useQueryClient();
  const [params, setParams] = useSearchParams();
  const step = stepOf(params.get('step'));
  const name = SETUP_STEPS[step - 1]!;
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const body = useRef<HTMLDivElement>(null);
  const focusError = useRef(false);
  /** Shows the problems at their fields; the first wrong field gets the focus once it is enabled again. */
  const showProblems = (problems: Record<string, string>) => {
    setFieldErrors(problems);
    focusError.current = Object.keys(problems).length > 0;
  };
  useEffect(() => {
    if (busy || !focusError.current) return;
    focusError.current = false;
    body.current?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
  }, [fieldErrors, busy]);

  const [proration, setProration] = useState<Proration>(settings.proration);
  const [lead, setLead] = useState(String(settings.lead_days));
  const [prenotice, setPrenotice] = useState(String(settings.prenotice_days));
  const [prefix, setPrefix] = useState(settings.mandate_prefix ?? suggestPrefix(settings.creditor?.name ?? ''));
  const empty = { name: '', address: '', creditor_id: '', iban: '' };
  const [creditor, setCreditor] = useState(empty);
  const [editing, setEditing] = useState(settings.creditor === null);
  const core = useCoreClub(true).data;
  // The name of the core as taken into the draft; offered: whether its answer was looked at.
  const [prefilled, setPrefilled] = useState<string | null>(null);
  const offered = useRef(false);

  // Fills the empty creditor name once with the name of the core, while no
  // creditor is saved and only if the file would print it unchanged, also
  // when the answer comes late; never over a typed name.
  useEffect(() => {
    if (offered.current || core === undefined || settings.creditor !== null || !editing) return;
    offered.current = true;
    const name = core.name;
    if (name === null || !core.fits || creditor.name !== '') return;
    // Checked again in the update: a key pressed before it ran wins.
    setCreditor((c) => (c.name === '' ? { ...c, name } : c));
    setPrefilled(name);
  }, [core, settings.creditor, editing, creditor.name]);

  const title = t(`setup.${name}.title`);
  useTitle(title);

  const go = (n: number) => {
    setError(null);
    setFieldErrors({});
    setParams({ step: String(n) });
  };
  const refresh = () => Promise.all([qc.invalidateQueries({ queryKey: keys.settings }), qc.invalidateQueries({ queryKey: keys.setup })]);

  /** Runs a call with every button locked; false when it failed (shown by error or at the field). */
  const call = async (fn: Call, onError?: (e: unknown) => boolean) => {
    setBusy(true);
    setError(null);
    try {
      await fn();
      return true;
    } catch (e) {
      if (!onError?.(e)) setError(e);
      return false;
    } finally {
      setBusy(false);
    }
  };
  const invalid = (e: unknown) => e instanceof ApiError && e.status === 400;

  const saveSettings = async (input: SettingsInput, onInvalid: () => void) => {
    const ok = await call(
      () => api.putSettings(input),
      (e) => {
        if (!invalid(e)) return false;
        onInvalid();
        return true;
      },
    );
    if (ok) await refresh();
    return ok;
  };

  const next = async () => {
    if (name === 'settings') {
      const problems: Record<string, string> = {};
      if (parseWhole(lead, LEAD_DAYS.min, LEAD_DAYS.max) === null) problems.lead = t('setup.settings.leadInvalid', LEAD_DAYS);
      if (parseWhole(prenotice, PRENOTICE_DAYS.min, PRENOTICE_DAYS.max) === null) problems.prenotice = t('setup.settings.prenoticeInvalid', PRENOTICE_DAYS);
      showProblems(problems);
      if (Object.keys(problems).length > 0) return;
      const input = { proration, lead_days: Number(lead.trim()), prenotice_days: Number(prenotice.trim()), mandate_prefix: settings.mandate_prefix };
      const refused = t('setup.settings.refused', { leadMin: LEAD_DAYS.min, leadMax: LEAD_DAYS.max, prenoticeMin: PRENOTICE_DAYS.min, prenoticeMax: PRENOTICE_DAYS.max });
      const ok = await saveSettings(input, () => showProblems({ prenotice: refused }));
      if (ok) go(step + 1);
      return;
    }
    if (name === 'creditor' && editing) {
      // A name only taken from the core is no entry: the step stays optional.
      const filled = Object.entries(creditor).some(([k, v]) => v.trim() !== '' && !(k === 'name' && prefilled !== null && v === prefilled));
      if (!filled && settings.creditor === null) return go(step + 1);
      if (!filled) {
        setEditing(false);
        return go(step + 1);
      }
      const problems = Object.fromEntries(Object.entries(creditorProblems(creditor)).map(([k, v]) => [k, t(v, { max: k === 'name' ? CREDITOR_NAME_MAX : CREDITOR_ADDRESS_MAX, lines: CREDITOR_ADDRESS_LINES })]));
      showProblems(problems);
      if (Object.keys(problems).length > 0) return;
      const ok = await call(
        () =>
          api.putCreditor({
            name: creditor.name.trim(),
            address: creditor.address.trim(),
            creditor_id: creditor.creditor_id.trim(),
            iban: normalIBAN(creditor.iban),
          }),
        (e) => {
          if (e instanceof ApiError && e.code === 'iban_outside_eea') showProblems({ iban: t('setup.creditor.ibanOutsideEEA') });
          else if (invalid(e)) showProblems({ creditor_id: t('setup.creditor.idInvalid') });
          else return false;
          return true;
        },
      );
      if (!ok) return;
      // The IBAN leaves the page with the form; the saved one shows only masked.
      if (settings.mandate_prefix === null && prefix.trim() === '') setPrefix(suggestPrefix(creditor.name));
      setCreditor(empty);
      setEditing(false);
      await refresh();
      return go(step + 1);
    }
    if (name === 'prefix') {
      const p = prefix.trim();
      if (p === '' && settings.mandate_prefix === null) return go(step + 1);
      if (!validPrefix(p)) return showProblems({ prefix: t('setup.prefix.invalid') });
      if (p === settings.mandate_prefix) return go(step + 1);
      // The other settings as saved: the prefix changes nothing else.
      const input = { proration: settings.proration, lead_days: settings.lead_days, prenotice_days: settings.prenotice_days, mandate_prefix: p };
      const ok = await saveSettings(input, () => showProblems({ prefix: t('setup.prefix.invalid') }));
      if (ok) go(step + 1);
      return;
    }
    go(step + 1);
  };

  const close = async (state: SetupClosing) => {
    const ok = await call(() => api.putSetup(state));
    if (!ok) return;
    await qc.invalidateQueries({ queryKey: keys.setup });
    const fresh = qc.getQueryData<SetupInfo>(keys.setup) ?? setup;
    const closed: SetupClosed = { setup: state, missing: SETUP_PARTS.filter(([k]) => !fresh.steps[k]).map(([k]) => k) };
    void navigate('/', { state: closed });
  };

  const lockedSubmit = (e: FormEvent) => {
    e.preventDefault();
    if (!busy) void next();
  };

  return (
    <SetupWizard
      title={title}
      step={step}
      steps={SETUP_STEPS.length}
      busy={busy}
      labels={{
        step: (n, all) => t('setup.step', { step: n, steps: all }),
        back: t('action.back'),
        next: t('action.next'),
        finish: t('setup.finish'),
        later: t('setup.later'),
        notNow: t('setup.notNow'),
      }}
      hint={
        <>
          {t('setup.hint')} <HelpLink href="/hilfe/beitraege#einrichtung" />
        </>
      }
      onBack={() => go(step - 1)}
      onNext={() => void next()}
      onFinish={() => void close('done')}
      onLater={() => void close('later')}
      onNotNow={() => void close('dismissed')}
    >
      <div ref={body} className="flex flex-col gap-3">
      {name === 'settings' && (
        <SettingsStep
          proration={proration}
          setProration={setProration}
          lead={lead}
          setLead={setLead}
          prenotice={prenotice}
          setPrenotice={setPrenotice}
          errors={fieldErrors}
          busy={busy}
          onSubmit={lockedSubmit}
        />
      )}
      {name === 'rates' && <RatesStep />}
      {name === 'creditor' && (
        <CreditorStep
          saved={settings.creditor}
          editing={editing}
          setEditing={(on) => {
            setFieldErrors({});
            setCreditor(on && settings.creditor ? { ...settings.creditor, iban: '' } : empty);
            setEditing(on);
          }}
          core={core}
          takeOver={(name) => {
            if (!settings.creditor) return;
            setFieldErrors({});
            setCreditor({ ...settings.creditor, name, iban: '' });
            setPrefilled(name);
            setEditing(true);
          }}
          prefilled={prefilled !== null && creditor.name === prefilled}
          value={creditor}
          setValue={setCreditor}
          errors={fieldErrors}
          busy={busy}
          onSubmit={lockedSubmit}
        />
      )}
      {name === 'prefix' && (
        <PrefixStep
          prefix={prefix}
          setPrefix={setPrefix}
          suggested={settings.mandate_prefix === null && prefix !== '' && prefix === suggestPrefix(settings.creditor?.name ?? '')}
          error={fieldErrors.prefix}
          busy={busy}
          onSubmit={lockedSubmit}
        />
      )}
      {name === 'summary' && <SummaryStep setup={setup} busy={busy} onGo={go} />}
      </div>
      <ChangeError error={error} />
      {error instanceof ApiError && error.code === 'key_unavailable' && (
        <p role="status" className="text-body-medium">
          {t('setup.creditor.keyUnavailable')}
        </p>
      )}
    </SetupWizard>
  );
}

function SettingsStep(props: {
  proration: Proration;
  setProration: (p: Proration) => void;
  lead: string;
  setLead: (v: string) => void;
  prenotice: string;
  setPrenotice: (v: string) => void;
  errors: Record<string, string>;
  busy: boolean;
  onSubmit: (e: FormEvent) => void;
}) {
  const { t } = useTranslation();
  const id = useId();
  const short = parseWhole(props.prenotice, PRENOTICE_DAYS.min, PRENOTICE_USUAL - 1) !== null;
  return (
    <form noValidate className="flex flex-col gap-4" onSubmit={props.onSubmit}>
      <p className="text-body-large">{t('setup.settings.intro')}</p>
      <fieldset className="flex flex-col gap-2">
        <legend className="text-title-small mb-2">{t('setup.settings.proration')}</legend>
        {PRORATIONS.map((p) => (
          <label key={p} className="flex min-h-12 items-start gap-3 py-1">
            <input
              type="radio"
              name={`${id}-proration`}
              value={p}
              checked={props.proration === p}
              disabled={props.busy}
              onChange={() => props.setProration(p)}
              aria-describedby={`${id}-${p}`}
              className="accent-primary mt-1 size-5 shrink-0"
            />
            <span className="flex min-w-0 flex-col">
              <span className="text-body-large">{t(`setup.settings.prorationName.${p}`)}</span>
              <span id={`${id}-${p}`} className="text-body-medium text-on-surface-variant">
                {t(`setup.settings.prorationText.${p}`)}
              </span>
            </span>
          </label>
        ))}
      </fieldset>
      <Field label={t('setup.settings.lead')} hint={t('setup.settings.leadHint', LEAD_DAYS)} error={props.errors.lead}>
        <Input inputMode="numeric" autoComplete="off" value={props.lead} disabled={props.busy} onChange={(e) => props.setLead(e.target.value)} className="max-w-40" />
      </Field>
      <Field
        label={t('setup.settings.prenotice')}
        hint={t(short ? 'setup.settings.prenoticeShort' : 'setup.settings.prenoticeHint', { ...PRENOTICE_DAYS, usual: PRENOTICE_USUAL })}
        error={props.errors.prenotice}
      >
        <Input
          inputMode="numeric"
          autoComplete="off"
          value={props.prenotice}
          disabled={props.busy}
          onChange={(e) => props.setPrenotice(e.target.value)}
          className="max-w-40"
        />
      </Field>
      {/* Enter in a field means "Weiter"; the visible buttons are those of the wizard. */}
      <button type="submit" hidden tabIndex={-1} aria-hidden="true" />
    </form>
  );
}

function RatesStep() {
  const { t, i18n } = useTranslation();
  const feeTypes = useFeeTypes();
  let body;
  if (feeTypes.isPending) body = <Loading />;
  else if (feeTypes.isError) body = <ErrorView error={feeTypes.error} retry={() => void feeTypes.refetch()} />;
  else if (feeTypes.data.length === 0) body = <p className="text-body-large">{t('setup.rates.noFeeTypes')}</p>;
  else {
    body = (
      <ul className="flex flex-col gap-2">
        {feeTypes.data.map((f) => (
          <li key={f.id} className="bg-surface-container-low border-outline-variant flex flex-col gap-0.5 rounded-medium border p-3">
            <span className="text-title-small break-words">{t('setup.rates.feeType', { name: f.name, department: f.department_name })}</span>
            <span className={f.current_rate ? 'text-body-medium' : 'text-body-medium text-on-surface-variant'}>
              {f.current_rate
                ? t('setup.rates.rate', { amount: formatCents(f.current_rate.amount_cents, i18n.language), kind: t(`rates.kindName.${f.current_rate.period_kind}`) })
                : t('setup.rates.none')}
            </span>
          </li>
        ))}
      </ul>
    );
  }
  return (
    <>
      <p className="text-body-large">{t('setup.rates.intro')}</p>
      {body}
      <div>
        <Button asChild variant="outline">
          <Link to="/rates">{t('setup.rates.edit')}</Link>
        </Button>
      </div>
    </>
  );
}

function CreditorStep(props: {
  saved: Creditor | null;
  editing: boolean;
  setEditing: (on: boolean) => void;
  /** The name at the core; undefined while it is asked. */
  core: CoreClub | undefined;
  /** Opens the form like "Ändern" with the name of the core; saves nothing. */
  takeOver: (name: string) => void;
  /** Whether the name in the form is the one taken from the core. */
  prefilled: boolean;
  value: { name: string; address: string; creditor_id: string; iban: string };
  setValue: (v: { name: string; address: string; creditor_id: string; iban: string }) => void;
  errors: Record<string, string>;
  busy: boolean;
  onSubmit: (e: FormEvent) => void;
}) {
  const { t } = useTranslation();
  const set = (k: keyof typeof props.value) => (e: { target: { value: string } }) => props.setValue({ ...props.value, [k]: e.target.value });
  const coreName = props.core?.name ?? null;
  const differs = props.saved !== null && coreName !== null && props.saved.name.trim() !== coreName;
  const differsId = useId();
  return (
    <>
      <Alert>
        <AlertTitle>{t('setup.creditor.bundesbankTitle')}</AlertTitle>
        <AlertDescription>{t('setup.creditor.bundesbank')}</AlertDescription>
      </Alert>
      {props.saved && !props.editing ? (
        <section aria-label={t('setup.creditor.saved')} className="flex flex-col gap-3">
          <dl className="grid grid-cols-1 gap-x-4 gap-y-1 sm:grid-cols-[max-content_1fr]">
            <dt className="text-label-large text-on-surface-variant">{t('setup.creditor.name')}</dt>
            <dd className="flex min-w-0 flex-col gap-1">
              <span className="text-body-large break-words">{props.saved.name}</span>
              <p id={differsId} aria-live="polite" className="text-body-medium text-on-surface-variant break-words empty:sr-only">
                {differs && (
                  <>
                    {t('setup.creditor.coreNameDiffers', { name: coreName })}
                    {props.core?.fits ? <> {t('setup.creditor.takeOverHint')}</> : <> {t('setup.creditor.coreNameUnfit', { max: CREDITOR_NAME_MAX })}</>}
                  </>
                )}
              </p>
              {differs && props.core?.fits && (
                <div>
                  <Button variant="outline" disabled={props.busy} aria-describedby={differsId} onClick={() => props.takeOver(coreName)}>
                    {t('setup.creditor.takeOver')}
                  </Button>
                </div>
              )}
            </dd>
            <dt className="text-label-large text-on-surface-variant">{t('setup.creditor.address')}</dt>
            <dd className="text-body-large break-words whitespace-pre-line">{props.saved.address}</dd>
            <dt className="text-label-large text-on-surface-variant">{t('setup.creditor.id')}</dt>
            <dd className="text-body-large break-all">{props.saved.creditor_id}</dd>
            <dt className="text-label-large text-on-surface-variant">{t('setup.creditor.iban')}</dt>
            <dd className="text-body-large break-all">{props.saved.iban}</dd>
          </dl>
          <div>
            <Button variant="outline" disabled={props.busy} onClick={() => props.setEditing(true)}>
              {t('setup.creditor.change')}
            </Button>
          </div>
        </section>
      ) : (
        <form noValidate className="flex flex-col gap-4" onSubmit={props.onSubmit}>
          <p className="text-body-medium text-on-surface-variant">{t(props.saved ? 'setup.creditor.changeIntro' : 'setup.creditor.optional')}</p>
          <Field
            label={t('setup.creditor.name')}
            liveHint
            hint={props.prefilled ? t(props.saved ? 'setup.creditor.takenOver' : 'setup.creditor.prefilled') : t('setup.creditor.nameHint', { max: CREDITOR_NAME_MAX })}
            error={props.errors.name}
          >
            <Input autoComplete="organization" maxLength={CREDITOR_NAME_MAX} value={props.value.name} disabled={props.busy} onChange={set('name')} />
          </Field>
          <Field label={t('setup.creditor.address')} hint={t('setup.creditor.addressHint', { max: CREDITOR_ADDRESS_MAX, lines: CREDITOR_ADDRESS_LINES })} error={props.errors.address}>
            <Textarea rows={3} maxLength={CREDITOR_ADDRESS_MAX} value={props.value.address} disabled={props.busy} onChange={set('address')} />
          </Field>
          <Field label={t('setup.creditor.id')} hint={t('setup.creditor.idHint')} error={props.errors.creditor_id}>
            <Input autoComplete="off" spellCheck={false} value={props.value.creditor_id} disabled={props.busy} onChange={set('creditor_id')} />
          </Field>
          <Field label={t('setup.creditor.iban')} hint={t('setup.creditor.ibanHint')} error={props.errors.iban}>
            <Input autoComplete="off" spellCheck={false} value={props.value.iban} disabled={props.busy} onChange={set('iban')} />
          </Field>
          {props.saved && (
            <div>
              <Button type="button" variant="outline" disabled={props.busy} onClick={() => props.setEditing(false)}>
                {t('setup.creditor.keep')}
              </Button>
            </div>
          )}
          <button type="submit" hidden tabIndex={-1} aria-hidden="true" />
        </form>
      )}
    </>
  );
}

function PrefixStep({
  prefix,
  setPrefix,
  suggested,
  error,
  busy,
  onSubmit,
}: {
  prefix: string;
  setPrefix: (p: string) => void;
  suggested: boolean;
  error?: string;
  busy: boolean;
  onSubmit: (e: FormEvent) => void;
}) {
  const { t } = useTranslation();
  const shown = validPrefix(prefix.trim()) ? prefix.trim() : t('setup.prefix.example');
  return (
    <form noValidate className="flex flex-col gap-4" onSubmit={onSubmit}>
      <p className="text-body-large">{t('setup.prefix.intro')}</p>
      <p className="text-body-medium text-on-surface-variant">{t('setup.prefix.lasting')}</p>
      <Field label={t('setup.prefix.label')} hint={t(suggested ? 'setup.prefix.suggested' : 'setup.prefix.hint')} error={error}>
        <Input autoComplete="off" spellCheck={false} maxLength={10} value={prefix} disabled={busy} onChange={(e) => setPrefix(e.target.value)} className="max-w-60" />
      </Field>
      <p className="text-body-large" aria-live="polite">
        {t('setup.prefix.preview', { reference: `${shown}-1` })}
      </p>
      <button type="submit" hidden tabIndex={-1} aria-hidden="true" />
    </form>
  );
}

function SummaryStep({ setup, busy, onGo }: { setup: SetupInfo; busy: boolean; onGo: (step: number) => void }) {
  const { t } = useTranslation();
  const rows = SETUP_PARTS.map(([key, step]) => ({ key, step, done: setup.steps[key] }));
  const missing = rows.filter((r) => !r.done);
  return (
    <>
      <p className="text-body-large">{t(missing.length === 0 ? 'setup.summary.complete' : 'setup.summary.incomplete')}</p>
      <ul className="flex flex-col gap-2">
        {rows.map((r) => (
          <li key={r.key} className="bg-surface-container-low border-outline-variant flex flex-wrap items-center justify-between gap-2 rounded-medium border p-3">
            <span className="flex min-w-0 items-start gap-3">
              {r.done ? (
                <Check aria-hidden="true" className="text-primary mt-0.5 size-5 shrink-0" />
              ) : (
                <CircleDashed aria-hidden="true" className="text-on-surface-variant mt-0.5 size-5 shrink-0" />
              )}
              <span className="flex min-w-0 flex-col">
                <span className="text-title-small">{t(`setup.${r.key}.title`)}</span>
                <span className="text-body-medium text-on-surface-variant">{t(r.done ? `setup.summary.done.${r.key}` : `setup.summary.missing.${r.key}`)}</span>
              </span>
            </span>
            <Button variant="ghost" disabled={busy} onClick={() => onGo(r.step)} aria-label={t('setup.summary.goLabel', { step: t(`setup.${r.key}.title`) })}>
              {t('setup.summary.go')}
            </Button>
          </li>
        ))}
      </ul>
    </>
  );
}
