import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { Link, useLocation, useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';
import { KeyRound, UserPlus } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { DEFAULT_SEED, SEED_SUGGESTIONS } from '@vereinos/ui/theme';
import { DomainSetup } from '@/components/domain-setup';
import { Forbidden } from '@/components/forbidden';
import { HelpLink } from '@/components/help-link';
import { PageHeading } from '@/components/page-heading';
import { TextField } from '@/components/text-field';
import { MemberStepFields, useMemberStep } from '@/components/wizard-member-step';
import { wrapButtonClass } from '@/components/wrap-button';
import { OFFERED, type Language } from '@/i18n';
import { saveAccountLanguage } from '@/lib/account-language';
import { ACCOUNTS_PATH } from '@/lib/accounts';
import { ApiError } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import {
  getClub,
  getWizard,
  saveClub,
  saveWizard,
  WIZARD_STEPS,
  type Club,
  type WizardState,
} from '@/lib/club';
import { useClubWizard } from '@/lib/club-wizard-context';
import { grantsHave, useGrants } from '@/lib/grants-context';
import { helpHref } from '@/lib/help';
import { RIGHT_MEMBERS_WRITE } from '@/lib/roles';
import { useSettings } from '@/lib/settings-context';
import { useApiError } from '@/lib/use-api-error';
import { SECURITY_PATH } from '@/pages/security';

/** State of a link into the wizard: restart at the first step (menu entry). */
export interface ClubWizardState {
  restart?: boolean;
}


const LAST_STEP = WIZARD_STEPS - 1;
/** Run once on the server; the wizard cannot check it (no API). */
const BACKUP_KEYGEN = 'sudo vos-core backup keygen';
const STEP_KEYS = ['language', 'club', 'member', 'domain', 'security'] as const;
const MEMBER_STEP = 2;

const optionClass =
  'flex min-h-12 cursor-pointer items-center gap-3 rounded-small px-3 text-body-large hover:bg-on-surface/8 has-focus-visible:outline-3 has-focus-visible:outline-solid has-focus-visible:outline-ring';
const cardClass = 'flex flex-col items-start gap-3 rounded-large bg-surface-container-low p-4';

type View = 'loading' | 'ready' | 'forbidden' | 'error';
type StoreResult = 'saved' | 'invalid' | 'failed' | 'unauthenticated';

/**
 * Setup wizard after the first setup: language, name and colour of the
 * club, the own account as a member (opt-in, skipped without
 * members.write), the DNS records of the domain, security tips (second
 * sign-in, second admin, backup key). Every step can be left with "Later" (remembers the
 * step, the home page reminds) or "Not now" (no reminder; Verwaltung → Verein
 * starts it again). Name and colour typed in are saved when leaving; if
 * that is not possible, the wizard says so and leaves only on a second
 * click, so nothing is lost silently. The member is created only with
 * "Next" of its step, never when leaving.
 */
export function ClubWizardPage() {
  const { t } = useTranslation();
  const { settings, update, setClub, previewColor } = useSettings();
  const { setWizard } = useClubWizard();
  const location = useLocation();
  const navigate = useNavigate();
  const onError = useApiError();
  const { auth } = useAuth();
  const account = auth.state === 'ready' ? auth.status.account : undefined;
  const grants = useGrants();
  // Without members.write the step is skipped; while the rights load it stays.
  const skipMember = grants.state === 'ready' && !grantsHave(grants, RIGHT_MEMBERS_WRITE);
  const memberStep = useMemberStep(account?.displayName ?? '');
  const restart = (location.state as ClubWizardState | null)?.restart === true;
  const [view, setView] = useState<View>('loading');
  const [attempt, setAttempt] = useState(0);
  const [step, setStep] = useState(0);
  const [wizardState, setWizardState] = useState<WizardState>('open');
  const [saved, setSaved] = useState<Club>({ name: '', color: null });
  const [name, setName] = useState('');
  const [color, setColor] = useState<string | null>(null);
  const [nameError, setNameError] = useState('');
  const [colorError, setColorError] = useState('');
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  // Saving name and colour failed once on leaving: the next "Later"/"Not now" leaves without.
  const [discard, setDiscard] = useState(false);
  const colorHint = useId();
  const unsaved = name.trim() !== saved.name || color !== saved.color;
  // The language last sent to the account, so leaving the first step sends it once.
  const sentLanguage = useRef<string | null>(null);
  // The account did not take the language once: the next way out of the first step goes on without it.
  const [languageFailed, setLanguageFailed] = useState(false);

  // location.key: the menu entry starts again even while the wizard is open.
  useEffect(() => {
    const controller = new AbortController();
    setView('loading');
    Promise.all([getWizard(controller.signal), getClub(controller.signal)]).then(
      ([wizard, club]) => {
        if (controller.signal.aborted) return;
        setWizard(wizard);
        setWizardState(wizard.state);
        setStep(restart ? 0 : wizard.step);
        setSaved(club);
        setName(club.name);
        setColor(club.color);
        setNameError('');
        setColorError('');
        setMessage('');
        setDiscard(false);
        setView('ready');
      },
      (err: unknown) => {
        if (controller.signal.aborted) return;
        const problem = onError(err);
        if (problem !== 'unauthenticated') setView(problem === 'forbidden' ? 'forbidden' : 'error');
      },
    );
    return () => controller.abort();
  }, [location.key, restart, attempt, onError, setWizard]);

  // A stored step at the member step goes on once the rights are known to lack members.write.
  useEffect(() => {
    if (view === 'ready' && step === MEMBER_STEP && skipMember) setStep(MEMBER_STEP + 1);
  }, [view, step, skipMember]);

  // An unsaved colour is only a preview: it ends with the wizard.
  useEffect(() => () => previewColor(undefined), [previewColor]);

  function changeName(value: string) {
    setName(value);
    setDiscard(false);
  }

  function pick(hex: string) {
    setColor(hex);
    setColorError('');
    setDiscard(false);
    previewColor(hex);
  }

  function goTo(next: number) {
    setMessage('');
    setDiscard(false);
    setStep(next);
  }

  function chooseLanguage(language: Language) {
    update({ language });
    setLanguageFailed(false);
    setMessage('');
  }

  /**
   * The wizard runs once the first account exists: the language chosen in
   * the first step goes to that account too, so the modules follow. On
   * failure the choice stays local and the first step says so; choosing
   * action again goes on without the account. False: stay on the step.
   */
  async function storeLanguage(action: string): Promise<boolean> {
    if (languageFailed || sentLanguage.current === settings.language) return true;
    setBusy(true);
    setMessage('');
    try {
      await saveAccountLanguage(settings.language);
      sentLanguage.current = settings.language;
      return true;
    } catch {
      setLanguageFailed(true);
      setMessage(t('clubWizard.language.saveFailed', { action }));
      return false;
    } finally {
      setBusy(false);
    }
  }

  async function storeWizard(state: WizardState, at: number) {
    const stored = await saveWizard({ state, step: at });
    setWizard(stored);
    setWizardState(stored.state);
  }

  async function leave(state: WizardState, action: string) {
    if (busy || memberStep.busy) return;
    if (step === 0 && !(await storeLanguage(action))) return;
    if (unsaved && !discard) {
      const result = await storeClub();
      if (result === 'unauthenticated') return;
      if (result !== 'saved') {
        setDiscard(true);
        setStep(1); // where the marked fields are
        setMessage(
          t(result === 'invalid' ? 'clubWizard.club.unsavedInvalid' : 'clubWizard.club.unsavedError', { action }),
        );
        return;
      }
    }
    setBusy(true);
    setMessage('');
    try {
      await storeWizard(state, step);
      navigate('/');
    } catch (err) {
      if (onError(err) !== 'unauthenticated') setMessage(t('clubWizard.error'));
      setBusy(false);
    }
  }

  /** Saves name and colour; marks the fields the core rejects. */
  async function storeClub(): Promise<StoreResult> {
    const trimmed = name.trim();
    setColorError('');
    if (!trimmed) {
      setNameError(t('clubWizard.club.nameErrors.required'));
      setMessage(t('clubWizard.club.checkFields'));
      return 'invalid';
    }
    setNameError('');
    setBusy(true);
    setMessage('');
    try {
      const stored = await saveClub({ name: trimmed, color });
      setClub(stored);
      setSaved(stored);
      previewColor(undefined);
      setName(stored.name);
      setColor(stored.color);
      return 'saved';
    } catch (err) {
      const problem = onError(err);
      if (problem === 'invalid' && err instanceof ApiError) {
        const reason = err.fields.name;
        if (reason) {
          setNameError(t(`clubWizard.club.nameErrors.${reason}`, t('clubWizard.club.nameErrors.invalid_chars')));
        }
        if (err.fields.color) setColorError(t('clubWizard.club.colorError'));
        setMessage(t('clubWizard.club.checkFields'));
        return 'invalid';
      }
      if (problem === 'unauthenticated') return 'unauthenticated';
      setMessage(t('clubWizard.error'));
      return 'failed';
    } finally {
      setBusy(false);
    }
  }

  async function saveClubStep() {
    if ((await storeClub()) === 'saved') goTo(skipMember ? MEMBER_STEP + 1 : MEMBER_STEP);
  }

  /**
   * The links of the last step leave the wizard: remember that step first,
   * so the home card stays (or stays away after "done") and the wizard
   * continues there. The link does not wait; a failure keeps the old state.
   */
  function rememberLastStep() {
    storeWizard(wizardState === 'done' ? 'done' : 'later', LAST_STEP).catch(() => {});
  }

  function submit(e: FormEvent) {
    e.preventDefault();
    if (busy || memberStep.busy) return;
    if (step === 0) void storeLanguage(t('clubWizard.next')).then((ok) => ok && goTo(1));
    else if (step === 1) void saveClubStep();
    else if (step === MEMBER_STEP) {
      setMessage('');
      void memberStep.submit().then((ok) => ok && goTo(MEMBER_STEP + 1));
    } else if (step === 3) goTo(4);
    else void leave('done', t('clubWizard.finish'));
  }

  if (view === 'loading') {
    return (
      <p role="status" className="text-body-large">
        {t('clubWizard.loading')}
      </p>
    );
  }
  if (view === 'forbidden') return <Forbidden />;
  if (view === 'error') {
    return (
      <div className="flex flex-col items-start gap-4">
        <PageHeading>{t('clubWizard.menu')}</PageHeading>
        <p role="alert" className="text-body-large">
          {t('clubWizard.error')}
        </p>
        <Button className={wrapButtonClass} onClick={() => setAttempt((n) => n + 1)}>
          {t('clubWizard.retry')}
        </Button>
      </div>
    );
  }

  const key = STEP_KEYS[step]!;
  const shownColor = color ?? DEFAULT_SEED;
  const custom = !SEED_SUGGESTIONS.some((s) => s.hex === shownColor);

  return (
    <form noValidate onSubmit={submit} className="flex flex-col gap-6">
      <header className="flex flex-col gap-2">
        <p aria-live="polite" aria-atomic="true" className="text-label-large text-on-surface-variant">
          {t('clubWizard.progress', { step: step + 1, total: WIZARD_STEPS })}
        </p>
        {/* A new heading per step takes the focus, so screen readers announce the step. */}
        <PageHeading key={key}>{t(`clubWizard.${key}.title`)}</PageHeading>
        <p className="text-body-large text-on-surface-variant">{t(`clubWizard.${key}.intro`)}</p>
      </header>

      {step === 0 && (
        <fieldset className="flex flex-col">
          <legend className="mb-1 text-title-small text-on-surface-variant">
            {t('clubWizard.language.label')}
          </legend>
          {OFFERED.map((language) => (
            <label key={language} lang={language} className={optionClass}>
              <input
                type="radio"
                name="vos-wizard-language"
                value={language}
                checked={settings.language === language}
                onChange={() => chooseLanguage(language)}
                className="size-5 accent-primary"
              />
              {t(`language.${language}`)}
            </label>
          ))}
        </fieldset>
      )}

      {step === 1 && (
        <>
          <TextField
            label={t('clubWizard.club.nameLabel')}
            hint={t('clubWizard.club.nameHint')}
            error={nameError || undefined}
            name="club_name"
            autoComplete="organization"
            maxLength={100}
            required
            value={name}
            onChange={(e) => changeName(e.target.value)}
          />
          <fieldset aria-describedby={colorHint} className="flex flex-col gap-2">
            <legend className="mb-1 text-title-small text-on-surface-variant">
              {t('clubWizard.club.colorLabel')}
            </legend>
            <p id={colorHint} className="text-body-medium text-on-surface-variant">
              {t('clubWizard.club.colorHint')}
            </p>
            <div className="grid grid-cols-1 gap-1 medium:grid-cols-2 expanded:grid-cols-3">
              {SEED_SUGGESTIONS.map((s) => (
                <label key={s.id} className={optionClass}>
                  <input
                    type="radio"
                    name="vos-club-color"
                    value={s.hex}
                    checked={shownColor === s.hex}
                    onChange={() => pick(s.hex)}
                    className="size-5 accent-primary"
                  />
                  <span
                    aria-hidden="true"
                    className="size-8 shrink-0 rounded-full border border-outline-variant"
                    style={{ backgroundColor: s.hex }}
                  />
                  {t(`clubWizard.club.colors.${s.id}`)}
                </label>
              ))}
            </div>
            <label className={optionClass}>
              <input
                type="color"
                name="club_color"
                value={shownColor}
                onChange={(e) => pick(e.target.value.toLowerCase())}
                aria-invalid={colorError ? true : undefined}
                className="size-10 shrink-0 cursor-pointer rounded-small border border-outline-variant bg-transparent"
              />
              <span>
                {t('clubWizard.club.custom')}
                {custom && <span className="sr-only">{` (${shownColor})`}</span>}
              </span>
            </label>
            {colorError && <p className="text-body-small text-error">{colorError}</p>}
          </fieldset>
        </>
      )}

      {step === MEMBER_STEP && <MemberStepFields step={memberStep} linked={account?.member === true} />}

      {step === 3 && <DomainSetup inWizard />}

      {step === 4 && (
        <div className="flex flex-col gap-4">
          <section aria-labelledby="wizard-reserve-title" className={cardClass}>
            <h2 id="wizard-reserve-title" className="text-title-medium">
              {t('clubWizard.security.reserveTitle')}
            </h2>
            <p className="text-body-large">{t('clubWizard.security.reserveText')}</p>
            <Button asChild variant="outline" className={wrapButtonClass}>
              <Link to={SECURITY_PATH} onClick={rememberLastStep}>
                <KeyRound aria-hidden="true" />
                {t('clubWizard.security.reserveLink')}
              </Link>
            </Button>
          </section>
          <section aria-labelledby="wizard-admin-title" className={cardClass}>
            <h2 id="wizard-admin-title" className="text-title-medium">
              {t('clubWizard.security.adminTitle')}
            </h2>
            <p className="text-body-large">{t('clubWizard.security.adminText')}</p>
            <Button asChild variant="outline" className={wrapButtonClass}>
              <Link to={ACCOUNTS_PATH} onClick={rememberLastStep}>
                <UserPlus aria-hidden="true" />
                {t('clubWizard.security.adminLink')}
              </Link>
            </Button>
          </section>
          <section aria-labelledby="wizard-backup-title" className={cardClass}>
            <h2 id="wizard-backup-title" className="text-title-medium">
              {t('clubWizard.security.backupTitle')}
            </h2>
            <p className="text-body-large">{t('clubWizard.security.backupText')}</p>
            <pre className="max-w-full rounded-small bg-surface-container-high px-3 py-2 whitespace-pre-wrap" translate="no">
              <code className="font-mono text-body-medium break-all">{BACKUP_KEYGEN}</code>
            </pre>
            <p className="text-body-large">{t('clubWizard.security.backupKeep')}</p>
            <HelpLink href={helpHref('backup')}>{t('clubWizard.security.backupHelp')}</HelpLink>
          </section>
        </div>
      )}

      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
        {message || (step === MEMBER_STEP ? memberStep.message : '')}
      </div>
      <p aria-live="polite" className="text-body-medium text-on-surface-variant empty:hidden">
        {busy || memberStep.busy ? t('clubWizard.saving') : ''}
      </p>

      <div className="flex flex-col gap-3">
        <div className="flex max-w-full flex-wrap gap-2">
          {step > 0 && (
            <Button
              type="button"
              variant="outline"
              className={wrapButtonClass}
              onClick={() => goTo(step === MEMBER_STEP + 1 && skipMember ? MEMBER_STEP - 1 : step - 1)}
            >
              {t('clubWizard.back')}
            </Button>
          )}
          <Button type="submit" className={wrapButtonClass} aria-disabled={busy || memberStep.busy || undefined}>
            {step === LAST_STEP ? t('clubWizard.finish') : t('clubWizard.next')}
          </Button>
        </div>
        <div className="flex max-w-full flex-wrap gap-2">
          <Button
            type="button"
            variant="ghost"
            className={wrapButtonClass}
            aria-disabled={busy || undefined}
            onClick={() => void leave('later', t('clubWizard.later'))}
          >
            {t('clubWizard.later')}
          </Button>
          <Button
            type="button"
            variant="ghost"
            className={wrapButtonClass}
            aria-disabled={busy || undefined}
            onClick={() => void leave('dismissed', t('clubWizard.notNow'))}
          >
            {t('clubWizard.notNow')}
          </Button>
        </div>
        <p className="text-body-small text-on-surface-variant">{t('clubWizard.skipHint')}</p>
      </div>
    </form>
  );
}
