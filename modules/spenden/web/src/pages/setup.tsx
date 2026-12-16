import { useQueryClient } from '@tanstack/react-query';
import { Check, CircleDashed } from 'lucide-react';
import { type FormEvent, useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate, useSearchParams } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { SetupWizard } from '@vereinos/ui/components/setup-wizard';
import { keys, useCoreClub, useSettings, useSetup } from '@/api/hooks';
import { Message } from '@/components/message';
import { HelpLink } from '@/components/page';
import { ChangeError, ErrorView, Loading, NoAccessPage } from '@/components/states';
import { api, ApiError } from '@/lib/api';
import { usePermissions } from '@/lib/rights';
import { SETUP_PARTS, SETUP_STEPS, type SetupClosed, type SetupClosing, stepOf } from '@/lib/setup';
import { useTitle } from '@/lib/title';
import { BackupBox, ClubFields, type ClubDraft, clubProblems, draftOf, Exemptions, FeeClause, settingsInput } from '@/pages/settings';
import type { Settings, SetupInfo } from '@/types';

/** The page /setup: the setup wizard, only with spenden.einrichten. */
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

/** The field of the club data a 400 of PUT /api/settings names; any other 400 blames no field. */
const SERVER_FIELDS: Record<string, keyof ClubDraft> = {
  club_name: 'club_name',
  club_address: 'street',
  'club_address.street': 'street',
  'club_address.postcode': 'postcode',
  'club_address.city': 'city',
  tax_office: 'tax_office',
  tax_number: 'tax_number',
  signer_name: 'signer_name',
  notify_role: 'notify_role',
};

/**
 * The wizard in five steps (club data, the question on membership fees,
 * backup, notice of the tax office, summary); the step stands in ?step=n.
 * "Weiter" saves the club data and the answer; the backup and the notice
 * are saved by their own controls. "Später", "Jetzt nicht" and "Fertig"
 * set the state of the wizard and lead to the donations.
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
  // A step after the first could not be saved because the club data are refused.
  const [clubNeeded, setClubNeeded] = useState(false);
  // The club data were refused without a field the form knows.
  const [clubRefused, setClubRefused] = useState(false);
  const [message, setMessage] = useState<string | null>(null);
  const [problems, setProblems] = useState<Partial<Record<keyof ClubDraft, string>>>({});
  const [draft, setDraft] = useState<ClubDraft>(() => draftOf(settings));
  const body = useRef<HTMLDivElement>(null);
  const focusError = useRef(false);
  const coreName = useCoreClub(true).data;
  // The name of the core as taken into the draft; offered: whether its answer was looked at.
  const [prefilled, setPrefilled] = useState<string | null>(null);
  const offered = useRef(false);

  // Fills the empty name once with the name of the core, while no name was
  // ever saved, also when the answer comes late; never over a typed name.
  useEffect(() => {
    if (offered.current || coreName === undefined || settings.club_name !== null) return;
    offered.current = true;
    if (coreName === null || draft.club_name !== '') return;
    // Checked again in the update: a key pressed before it ran wins.
    setDraft((d) => (d.club_name === '' ? { ...d, club_name: coreName } : d));
    setPrefilled(coreName);
  }, [coreName, settings.club_name, draft.club_name]);

  /** Shows the problems (already translated) at their fields; the first gets the focus once the fields are enabled again. */
  const showProblems = (p: Partial<Record<keyof ClubDraft, string>>) => {
    setProblems(p);
    focusError.current = Object.keys(p).length > 0;
  };
  useEffect(() => {
    if (busy || !focusError.current) return;
    focusError.current = false;
    const bad = body.current?.querySelector<HTMLElement>('[aria-invalid="true"]');
    (bad?.matches('fieldset') ? bad.querySelector<HTMLElement>('input') : bad)?.focus();
  }, [problems, busy]);

  const title = t(`setup.${name}.title`);
  useTitle(title);

  const go = (n: number) => {
    setError(null);
    setClubNeeded(false);
    setClubRefused(false);
    setMessage(null);
    setProblems({});
    setParams({ step: String(n) });
  };
  const refresh = () => Promise.all([qc.invalidateQueries({ queryKey: keys.settings }), qc.invalidateQueries({ queryKey: keys.setup })]);

  /** Runs a call with every button locked; false when it failed (shown as error or at a field by onError). */
  const call = async (fn: Call, onError?: (e: unknown) => boolean) => {
    setBusy(true);
    setError(null);
    setClubNeeded(false);
    setClubRefused(false);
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

  /**
   * PUT /api/settings with every field of the draft. In the first step a 400
   * or an unknown role stands at its field; in a later step the club data
   * were refused, so the error leads back to them.
   */
  const save = async (d: ClubDraft) => {
    const ok = await call(
      () => api.putSettings(settingsInput(d)),
      (e) => {
        if (!(e instanceof ApiError) || (e.code !== 'unknown_role' && e.status !== 400)) return false;
        if (name !== 'club') setClubNeeded(true);
        else if (e.code === 'unknown_role') showProblems({ notify_role: t('error.code.unknown_role') });
        else {
          const at = SERVER_FIELDS[e.detail.field ?? ''];
          if (at) showProblems({ [at]: t('setup.club.refused') });
          else {
            showProblems({});
            setClubRefused(true);
          }
        }
        return true;
      },
    );
    if (ok) await refresh();
    return ok;
  };

  const next = async () => {
    if (name === 'club') {
      const p = clubProblems(draft);
      showProblems(Object.fromEntries(Object.entries(p).map(([k, v]) => [k, t(v, { max: 0 })])));
      if (Object.keys(p).length > 0) return;
      if (await save(draft)) go(step + 1);
      return;
    }
    // Without an answer the step stays open; the summary says so.
    if (name === 'fee' && draft.fee_clause !== null && draft.fee_clause !== settings.fee_clause) {
      // The club data as saved, so that only the answer changes.
      if (await save({ ...draftOf(settings), fee_clause: draft.fee_clause })) go(step + 1);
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
          {t('setup.hint')} <HelpLink href="/hilfe/spenden#einrichtung" />
        </>
      }
      onBack={() => go(step - 1)}
      onNext={() => void next()}
      onFinish={() => void close('done')}
      onLater={() => void close('later')}
      onNotNow={() => void close('dismissed')}
    >
      <div ref={body} className="flex flex-col gap-4">
        {name === 'club' && (
          <form noValidate className="flex flex-col gap-4" onSubmit={lockedSubmit}>
            <p className="text-body-large">{t('setup.club.intro')}</p>
            <ClubFields
              draft={draft}
              setDraft={setDraft}
              error={(k) => problems[k]}
              readOnly={busy}
              savedName={settings.club_name}
              nameHint={prefilled !== null && draft.club_name === prefilled ? t('setup.club.prefilled') : undefined}
            />
            {/* Enter in a field means "Weiter"; the visible buttons are those of the wizard. */}
            <button type="submit" hidden tabIndex={-1} aria-hidden="true" />
          </form>
        )}
        {name === 'fee' && (
          <>
            <p className="text-body-large">{t('setup.fee.intro')}</p>
            <FeeClause value={draft.fee_clause} onChange={(v) => setDraft((d) => ({ ...d, fee_clause: v }))} disabled={busy} />
          </>
        )}
        {name === 'backup' && (
          <>
            <p className="text-body-large">{t('setup.backup.intro')}</p>
            <BackupBox
              settings={settings}
              canConfirm
              heading={false}
              busy={busy}
              error={null}
              onConfirm={async () => {
                const ok = await call(() => api.confirmBackup());
                if (ok) await refresh();
                return ok;
              }}
            />
          </>
        )}
        {name === 'exemption' && (
          <>
            <p className="text-body-large">{t('setup.exemption.intro')}</p>
            <Done done={setup.steps.exemption} text={t(setup.steps.exemption ? 'setup.exemption.done' : 'setup.exemption.missing')} />
            <Alert role="note">
              <AlertDescription className="flex flex-col gap-2">
                <span>{t('issue.liabilityPlain')}</span>
                <span>{t('issue.liability')}</span>
              </AlertDescription>
            </Alert>
            <Message text={message} />
            <Exemptions onMessage={setMessage} canDelete={false} />
          </>
        )}
        {name === 'summary' && <SummaryStep setup={setup} busy={busy} onGo={go} />}
      </div>
      <ChangeError error={error} />
      {clubRefused && (
        <Alert role="alert" variant="destructive">
          <AlertDescription>{t('setup.club.refusedAll')}</AlertDescription>
        </Alert>
      )}
      {clubNeeded && (
        <Alert role="alert" variant="destructive" className="flex-col">
          <AlertDescription>{t('setup.club.needed')}</AlertDescription>
          <Button variant="outline" disabled={busy} onClick={() => go(1)}>
            {t('setup.club.goTo')}
          </Button>
        </Alert>
      )}
    </SetupWizard>
  );
}

/** Whether a step is done, with a symbol besides the text. */
function Done({ done, text }: { done: boolean; text: string }) {
  return (
    <p className="text-body-large flex items-start gap-3">
      {done ? (
        <Check aria-hidden="true" className="text-primary mt-0.5 size-5 shrink-0" />
      ) : (
        <CircleDashed aria-hidden="true" className="text-on-surface-variant mt-0.5 size-5 shrink-0" />
      )}
      <span>{text}</span>
    </p>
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
