import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Input } from '@vereinos/ui/components/input';
import { SetupWizard } from '@vereinos/ui/components/setup-wizard';
import { formatDay, isDay } from '@/lib/format';
import { DISCONNECT_HELP, INBOX_HELP, inboxApi, offered, sourceName } from '@/lib/inbox';
import type { WizardDraft } from '@/lib/inbox-hint';
import type { CoreSource, InboxSource } from '@/types';
import { Choice } from './choice';
import { Field } from './field';
import { InboxError } from './inbox-error';
import { HelpLink } from './page';

const STEPS = ['source', 'cutoff', 'check'] as const;

/**
 * The wizard "Quelle anschließen" in three steps: the source (of the
 * core's available ones, those it cannot reach with a hint), the cutoff
 * (the default of the server, fixed afterwards) and a check; "Anschließen"
 * sends {module, cutoff_on}. "Später" hands the page what was chosen
 * (onLater), "Jetzt nicht" closes it (onNotNow); a draft of "Später"
 * starts it again where it stood. A disconnected source (in
 * disconnected) is connected again the same way; the cutoff step says what
 * comes back.
 */
export function ConnectWizard({
  available,
  disconnected = [],
  cutoffDefault,
  draft,
  onConnected,
  onLater,
  onNotNow,
}: {
  available: CoreSource[];
  /** The modules of available that are disconnected sources. */
  disconnected?: string[];
  cutoffDefault: string | null;
  draft?: WizardDraft | null;
  onConnected: (src: InboxSource, name: string) => void;
  onLater: (draft: WizardDraft) => void;
  onNotNow: () => void;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const sources = offered(available);
  const resumed = draft && sources.some((s) => s.module === draft.module) ? draft.module : '';
  const [step, setStep] = useState(resumed ? 2 : 1);
  const [module, setModule] = useState(resumed || (sources.length === 1 ? sources[0]!.module : ''));
  const [cutoff, setCutoff] = useState(draft?.cutoff || cutoffDefault || '');
  const [need, setNeed] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const name = STEPS[step - 1]!;
  const chosen = sources.find((s) => s.module === module);

  const next = () => {
    if (name === 'source' && !chosen) return setNeed('inbox.wizard.source.need');
    if (name === 'cutoff' && !isDay(cutoff)) return setNeed('inbox.wizard.cutoff.need');
    setNeed(null);
    setError(null);
    setStep(step + 1);
  };

  const connect = async () => {
    if (!chosen || !isDay(cutoff) || busy) return;
    setBusy(true);
    setError(null);
    try {
      const src = await inboxApi.connect(chosen.module, cutoff);
      onConnected(src, sourceName(chosen.name, chosen.module, lang));
    } catch (e) {
      setError(e);
      setBusy(false);
    }
  };

  return (
    <SetupWizard
      title={t(`inbox.wizard.${name}.title`)}
      step={step}
      steps={STEPS.length}
      busy={busy}
      headingLevel="h2"
      labels={{
        step: (n, all) => t('inbox.wizard.step', { step: n, steps: all }),
        back: t('action.back'),
        next: t('action.next'),
        finish: t('inbox.wizard.connect'),
        later: t('inbox.wizard.later'),
        notNow: t('inbox.wizard.notNow'),
      }}
      hint={t('inbox.wizard.hint')}
      onBack={() => {
        setNeed(null);
        setError(null);
        setStep(step - 1);
      }}
      onNext={next}
      onFinish={() => void connect()}
      onLater={() => onLater({ module, cutoff: isDay(cutoff) ? cutoff : '' })}
      onNotNow={onNotNow}
      className="bg-surface-container-low border-outline-variant rounded-large border p-4"
    >
      <p className="text-body-large">{t(`inbox.wizard.${name}.intro`)}</p>
      {name === 'source' && (
        <Choice
          legend={t('inbox.wizard.source.legend')}
          value={module}
          onChange={(m) => {
            setModule(m);
            setNeed(null);
          }}
          error={need ? t(need) : undefined}
          options={sources.map((s) => ({
            value: s.module,
            label: sourceName(s.name, s.module, lang),
            hint: [
              t('inbox.wizard.source.kinds', { kinds: new Intl.ListFormat(lang, { type: 'conjunction' }).format(s.kinds.map((k) => sourceName(k.name, k.kind, lang))) }),
              s.reachable ? '' : t('inbox.wizard.source.unreachable'),
            ]
              .filter(Boolean)
              .join(' '),
          }))}
        />
      )}
      {name === 'cutoff' && (
        <>
          {/* Connecting again always works, so the rule of changing the cutoff does not fit there; what comes back does. */}
          {disconnected.includes(module) ? (
            <div className="flex flex-nowrap items-start gap-1">
              <p className="text-body-medium" data-inbox-wizard-reconnect="">
                {t('inbox.wizard.cutoff.reconnect')}
              </p>
              <HelpLink href={`${DISCONNECT_HELP}#wieder-anschliessen`} iconOnly label={t('inbox.wizard.cutoff.reconnectHelp')} className="-mt-3 shrink-0" />
            </div>
          ) : (
            <div className="flex flex-nowrap items-start gap-1">
              <p className="text-body-medium">{t('inbox.wizard.cutoff.fixed')}</p>
              <HelpLink href={`${INBOX_HELP}#stichtag`} iconOnly label={t('inbox.wizard.cutoff.help')} className="-mt-3 shrink-0" />
            </div>
          )}
          <Field label={t('inbox.wizard.cutoff.label')} hint={cutoffDefault ? t('inbox.wizard.cutoff.hintDefault') : undefined} error={need ? t(need) : undefined}>
            <Input
              type="date"
              value={cutoff}
              onChange={(e) => {
                setCutoff(e.target.value);
                setNeed(null);
              }}
            />
          </Field>
        </>
      )}
      {name === 'check' && chosen && (
        <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1">
          <dt className="text-on-surface-variant">{t('inbox.wizard.check.source')}</dt>
          <dd>{sourceName(chosen.name, chosen.module, lang)}</dd>
          <dt className="text-on-surface-variant">{t('inbox.wizard.check.cutoff')}</dt>
          <dd>{isDay(cutoff) ? formatDay(cutoff, lang) : cutoff}</dd>
        </dl>
      )}
      <InboxError error={error} />
    </SetupWizard>
  );
}
