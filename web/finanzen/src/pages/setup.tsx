import { useQueryClient } from '@tanstack/react-query';
import { Check, ChevronDown, CircleDashed, Plus } from 'lucide-react';
import { useCallback, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate, useSearchParams } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { SetupWizard } from '@vereinos/ui/components/setup-wizard';
import { keys, useAccounts, useCategories, useSettings, useSetup } from '@/api/hooks';
import { AccountDialog } from '@/components/account-dialog';
import { type AccountAction, AccountList } from '@/components/account-list';
import { CostCenterDialog } from '@/components/cost-center-dialog';
import { Message } from '@/components/message';
import { OpeningDialog } from '@/components/opening-dialog';
import { HelpLink } from '@/components/page';
import { SettingsForm } from '@/components/settings-form';
import { ChangeError, Empty, ErrorView, Loading } from '@/components/states';
import { TemplatePicker } from '@/components/template-picker';
import { YearCard } from '@/components/year-card';
import { api } from '@/lib/api';
import { useReturnFocus } from '@/lib/return-focus';
import { SETUP_PARTS, SETUP_STEPS, type SetupClosed, type SetupClosing, type SetupStep, firstOpenStep, stepOf } from '@/lib/setup';
import { useTitle } from '@/lib/title';
import { CostCenters } from '@/pages/categories';
import type { CostCenter, Settings, SetupInfo } from '@/types';

/** The section of the help on the setup (docs/hilfe/<lang>/finanzen-einrichten.md) for each step. */
const HELP: Record<SetupStep, string> = {
  fiscal_year: '/hilfe/finanzen-einrichten#geschaeftsjahr',
  accounts: '/hilfe/finanzen-einrichten#konten',
  categories: '/hilfe/finanzen-einrichten#kategorien',
  settings: '/hilfe/finanzen-einrichten#einstellungen',
  summary: '/hilfe/finanzen-einrichten#assistent',
};

/** The page /setup: the setup wizard; the app wraps it in SetupOnly (finanzen.einrichten). */
export function SetupPage() {
  const settings = useSettings();
  const setup = useSetup();
  if (settings.isPending || setup.isPending) return <Loading />;
  if (settings.isError) return <ErrorView error={settings.error} retry={() => void settings.refetch()} />;
  if (setup.isError) return <ErrorView error={setup.error} retry={() => void setup.refetch()} />;
  return <Wizard settings={settings.data} setup={setup.data} />;
}

/**
 * The wizard in five steps (fiscal year, accounts with their opening
 * balances, categories, settings, summary); the step stands in ?step=n.
 * Without it the wizard resumes at the first open step, or at the
 * summary with every step done; it keeps that start while steps get done.
 * The steps save through their own controls and dialogs, the settings
 * with "Weiter". "Später", "Jetzt nicht" and "Fertig" set the state of
 * the wizard and lead to the cash book.
 */
function Wizard({ settings, setup }: { settings: Settings; setup: SetupInfo }) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const qc = useQueryClient();
  const [params, setParams] = useSearchParams();
  const param = params.get('step');
  const [start] = useState(() => firstOpenStep(setup.steps));
  const step = param === null ? start : stepOf(param);
  const name = SETUP_STEPS[step - 1]!;
  const [closing, setClosing] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const [message, setMessage] = useState<string | null>(null);
  // A change of an account that waits for a second person (F4d-vi): the message links to the approvals.
  const [waiting, setWaiting] = useState(false);
  const settingsForm = useRef<HTMLFormElement>(null);
  const busy = closing || saving;

  const title = t(`setup.${name}.title`);
  useTitle(title);

  const go = (n: number) => {
    setError(null);
    setMessage(null);
    setWaiting(false);
    setParams({ step: String(n) });
  };
  /** A step changed the data: its message, and the progress anew. */
  const changed = useCallback(
    (m: string, wait = false) => {
      setMessage(m);
      setWaiting(wait);
      void qc.invalidateQueries({ queryKey: keys.setup });
    },
    [qc],
  );

  const next = () => {
    if (name === 'settings') {
      settingsForm.current?.requestSubmit();
      return;
    }
    go(step + 1);
  };

  const close = async (state: SetupClosing) => {
    setClosing(true);
    setError(null);
    try {
      const fresh = await api.putSetup(state);
      qc.setQueryData(keys.setup, fresh);
      const closed: SetupClosed = { setup: state, missing: SETUP_PARTS.filter(([k]) => !fresh.steps[k]).map(([k]) => k) };
      void navigate('/', { state: closed });
    } catch (e) {
      setError(e);
      setClosing(false);
    }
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
      hint={t('setup.hint')}
      onBack={() => go(step - 1)}
      onNext={next}
      onFinish={() => void close('done')}
      onLater={() => void close('later')}
      onNotNow={() => void close('dismissed')}
    >
      <div className="flex flex-col gap-3">
        <div className="flex flex-col items-start" data-setup-intro="">
          <p className="text-body-large">{t(`setup.${name}.intro`)}</p>
          <HelpLink href={HELP[name]} className="-ms-3 -mb-2" />
        </div>
        <Message text={message} waiting={waiting}>
          {waiting && (
            <>
              {/* "Weiter" stays open: a request is no dead end of the wizard. */}
              {name === 'accounts' && <p className="text-body-medium">{t('accountChange.setupGoOn')}</p>}
              {name === 'summary' && <p className="text-body-medium">{t('settingChange.setupGoOn')}</p>}
              <Button asChild variant="outline">
                <Link to="/approvals">{t('accountChange.toApprovals')}</Link>
              </Button>
            </>
          )}
        </Message>
        {name === 'fiscal_year' && (
          <>
            <Done done={setup.steps.fiscal_year} text={t(setup.steps.fiscal_year ? 'setup.fiscal_year.done' : 'setup.fiscal_year.missing', { year: setup.year })} />
            <YearCard wizard onDone={changed} />
          </>
        )}
        {name === 'accounts' && <AccountsStep setup={setup} onDone={changed} onGo={go} />}
        {name === 'categories' && <CategoriesStep settings={settings} onDone={changed} />}
        {name === 'settings' && (
          <SettingsForm
            settings={settings}
            wizard={{ formRef: settingsForm, onBusy: setSaving }}
            onDone={(m, wait) => {
              void qc.invalidateQueries({ queryKey: keys.setup });
              go(step + 1);
              // A requested role (F4d-ix) is done for the wizard: the message says it waits, the next step stays open.
              if (wait) {
                setMessage(m);
                setWaiting(true);
              }
            }}
          />
        )}
        {name === 'summary' && <SummaryStep setup={setup} busy={busy} onGo={go} />}
      </div>
      <ChangeError error={error} />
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

type AccountOpen = { kind: 'create' } | AccountAction | null;

/** Step 2: the accounts of the latest open year with "Konto anlegen" and their opening balances; without a year a way back to step 1. */
function AccountsStep({ setup, onDone, onGo }: { setup: SetupInfo; onDone: (message: string, waiting?: boolean) => void; onGo: (step: number) => void }) {
  const { t } = useTranslation();
  const year = setup.year;
  const accounts = useAccounts(year, year !== null);
  const [open, setOpen] = useState<AccountOpen>(null);
  const focus = useReturnFocus();
  if (year === null) {
    return (
      <Empty title={t('setup.accounts.noYear')} text={t('setup.accounts.noYearText')}>
        <Button variant="outline" onClick={() => onGo(1)}>
          {t('setup.accounts.toYear')}
        </Button>
      </Empty>
    );
  }
  const show = (o: Exclude<AccountOpen, null>, from: HTMLElement) => {
    focus.remember(from);
    setOpen(o);
  };
  const close = () => {
    setOpen(null);
    focus.restore();
  };
  const done = (m: string, waiting = false) => {
    setOpen(null);
    onDone(m, waiting);
    focus.restore();
  };
  return (
    <>
      <Done done={setup.steps.accounts} text={t(setup.steps.accounts ? 'setup.accounts.done' : 'setup.accounts.missing', { year })} />
      <Button className="self-start" onClick={(e) => show({ kind: 'create' }, e.currentTarget)}>
        <Plus aria-hidden="true" />
        {t('accounts.create')}
      </Button>
      {accounts.isPending ? (
        <Loading />
      ) : accounts.isError ? (
        <ErrorView error={accounts.error} retry={() => void accounts.refetch()} />
      ) : (
        <AccountList accounts={accounts.data.accounts} year={year} onOpen={show} />
      )}
      {open?.kind === 'create' && <AccountDialog onClose={close} onDone={done} />}
      {open?.kind === 'edit' && <AccountDialog account={open.account} onClose={close} onDone={done} />}
      {open?.kind === 'opening' && <OpeningDialog account={open.account} year={open.year} onClose={close} onDone={done} />}
    </>
  );
}

/** Step 3: the template, how many categories there are, and the cost centres folded away. */
function CategoriesStep({ settings, onDone }: { settings: Settings; onDone: (message: string) => void }) {
  const { t } = useTranslation();
  const categories = useCategories();
  const [open, setOpen] = useState<{ costCenter?: CostCenter } | null>(null);
  const focus = useReturnFocus();
  const active = (categories.data ?? []).filter((c) => c.active).length;
  const close = () => {
    setOpen(null);
    focus.restore();
  };
  return (
    <>
      <TemplatePicker current={settings.template} onDone={onDone} />
      {categories.isPending ? (
        <Loading />
      ) : categories.isError ? (
        <ErrorView error={categories.error} retry={() => void categories.refetch()} />
      ) : (
        <Done done={active > 0} text={t('setup.categories.count', { count: active })} />
      )}
      <Button asChild variant="outline" className="self-start">
        <Link to="/categories?from=setup">{t('setup.categories.toList')}</Link>
      </Button>
      <details className="group border-outline-variant rounded-medium border">
        <summary className="text-title-medium flex min-h-12 cursor-pointer items-center justify-between gap-2 px-4 focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-ring">
          <span>{t('setup.categories.costCenters')}</span>
          <ChevronDown aria-hidden="true" className="text-on-surface-variant size-5 shrink-0 transition-transform group-open:rotate-180 motion-reduce:transition-none" />
        </summary>
        <div className="flex flex-col gap-3 px-4 pb-4">
          <CostCenters
            heading={false}
            onOpen={(costCenter, from) => {
              focus.remember(from);
              setOpen({ costCenter });
            }}
          />
        </div>
      </details>
      {open && (
        <CostCenterDialog
          costCenter={open.costCenter}
          onClose={close}
          onDone={(m) => {
            close();
            onDone(m);
          }}
        />
      )}
    </>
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
                <span className="text-body-medium text-on-surface-variant">
                  {t(r.done ? `setup.summary.done.${r.key}` : `setup.summary.missing.${r.key}`, { year: setup.year })}
                </span>
              </span>
            </span>
            <Button variant="ghost" disabled={busy} onClick={() => onGo(r.step)} aria-label={t('setup.summary.goLabel', { step: t(`setup.${r.key}.title`) })}>
              {t('setup.summary.go')}
            </Button>
          </li>
        ))}
      </ul>
      <p className="text-body-medium text-on-surface-variant">{t('setup.summary.later')}</p>
    </>
  );
}
