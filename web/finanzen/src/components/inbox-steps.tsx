import { Check, Hourglass, Lock } from 'lucide-react';
import { type ReactNode, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { useEntry, useMe, useYears } from '@/api/hooks';
import { noticeKey, useApprovalNotice } from '@/lib/approval-notice';
import { guidedOf, LINK_HELP, sourceName } from '@/lib/inbox';
import { useOnline } from '@/lib/online';
import type { InboxProposal, InboxSource, ReverseResult } from '@/types';
import { EntryCard, EntryFacts, LinkConfirm } from './inbox-link';
import { InboxError } from './inbox-error';
import { Message } from './message';
import { HelpLink } from './page';
import { ReverseDialog } from './reverse-dialog';

type StepState = 'open' | 'waiting' | 'done' | 'closed' | 'locked';

/** Loads the proposal anew. */
type Reload = () => Reloaded;
type Reloaded = Promise<unknown>;

/** One numbered step as a card: number, title, state, what to do and at most one button. */
function Step({ n, title, state, children }: { n: number; title: string; state: StepState; children: ReactNode }) {
  const { t } = useTranslation();
  const icon =
    state === 'done' ? (
      <Check aria-hidden="true" className="size-5" />
    ) : state === 'waiting' ? (
      <Hourglass aria-hidden="true" className="text-tertiary size-5" />
    ) : state === 'locked' || state === 'closed' ? (
      <Lock aria-hidden="true" className="size-5" />
    ) : null;
  return (
    <li
      className={`bg-surface-container-low rounded-medium flex flex-col items-start gap-2 border p-4 ${state === 'open' ? 'border-primary' : 'border-transparent'}`}
      data-inbox-step={n}
      data-state={state}
    >
      <div className="flex flex-wrap items-center gap-2">
        <span className="text-label-large">{t('inbox.steps.number', { n })}</span>
        <span className="bg-surface-container-highest text-label-large rounded-full inline-flex items-center gap-1 px-2 py-0.5" data-inbox-step-state="">
          {icon}
          {t(`inbox.steps.state.${state}`)}
        </span>
      </div>
      <h3 className="text-title-medium">{title}</h3>
      {children}
    </li>
  );
}

/**
 * The guided reversal of a proposal whose source changed or reversed an
 * entry booked from it ("Die Quelle hat einen gebuchten Eintrag
 * geändert/storniert"): step 1 reverses the booking through the
 * ReverseDialog of the cash book (four eyes included; waiting, done or
 * impossible in a closed year), step 2 books the new revision in the form
 * below or links the reversal. Readers see the steps and their state
 * without buttons. error is a refusal that names a step (reverse_first,
 * use_match, a failed link); "Später" leads back to the inbox, the state
 * lies on the server.
 */
export function GuidedSteps({
  p,
  source,
  decide,
  backTo,
  error,
  onReload,
  onLinked,
  onFailed,
}: {
  p: InboxProposal;
  source: InboxSource | undefined;
  decide: boolean;
  backTo: string;
  error: unknown;
  onReload: Reload;
  onLinked: (docNo: string) => void;
  onFailed: (e: unknown) => void;
}) {
  const { t, i18n } = useTranslation();
  const online = useOnline();
  const today = useMe().data?.today ?? '';
  const years = useYears();
  const bookedQuery = useEntry(p.proposal.reverse?.entry_id ?? null);
  const booked = bookedQuery.data;
  const notice = useApprovalNotice();
  const reversal = useEntry(p.proposal.reverse?.reversed_by_id ?? null).data;
  const [reversing, setReversing] = useState(false);
  const [linking, setLinking] = useState(false);
  const [message, setMessage] = useState<{ text: string; waiting: boolean } | null>(null);
  const yearClosed = booked !== undefined && years.data?.find((y) => y.year === booked.year)?.state === 'CLOSED';
  const g = guidedOf(p, yearClosed);
  if (!g) return null;
  const name = sourceName(source?.name, p.source, i18n.language);
  const step2: StepState = g.step1 === 'done' ? 'open' : 'locked';
  const reversed = (result: ReverseResult) => {
    setReversing(false);
    setMessage(
      result.approval
        ? { text: t('inbox.steps.requested', { notice: t(noticeKey(result.notified)) }), waiting: true }
        : { text: t('inbox.steps.reversed', { docNo: result.entries.map((e) => e.doc_no).join(', ') }), waiting: false },
    );
    void onReload();
  };
  return (
    <section aria-labelledby="inbox-steps" className="border-outline-variant flex flex-col gap-3 rounded-medium border p-4" data-inbox-steps={g.kind}>
      <div className="flex flex-nowrap items-center gap-1">
        <h2 id="inbox-steps" className="text-title-large">
          {t(`inbox.steps.title.${g.kind}`)}
        </h2>
        <HelpLink href={`${LINK_HELP}#${g.kind === 'changed' ? 'geaendert' : 'storno'}`} iconOnly label={t('inbox.steps.help')} className="shrink-0" />
      </div>
      <p className="text-body-medium">{t(`inbox.steps.intro.${g.kind}`)}</p>
      <Message text={message?.text ?? null} waiting={message?.waiting} focus />
      <InboxError error={error} />
      <ol className="flex flex-col gap-3">
        <Step n={1} title={booked ? t('inbox.steps.reverseTitle', { docNo: booked.doc_no }) : t('inbox.steps.reverseTitlePlain')} state={g.step1}>
          {booked && <EntryFacts e={booked} />}
          {g.step1 === 'open' && <p className="text-body-medium">{t('inbox.steps.reverseOpen')}</p>}
          {g.step1 === 'open' && decide && (
            <Button disabled={!online || !booked || !today} onClick={() => setReversing(true)}>
              {t('inbox.steps.reverse')}
            </Button>
          )}
          {g.step1 === 'open' && decide && bookedQuery.isError && (
            <p className="text-body-medium text-on-surface-variant" data-inbox-step-no-entry="">
              {t('inbox.steps.noEntry')}
            </p>
          )}
          {g.step1 === 'waiting' && (
            <>
              <p className="text-body-medium" data-inbox-step-waiting="">
                {t('inbox.steps.waiting', { notice })}
              </p>
              <div className="flex flex-wrap items-center gap-x-2">
                <Link to="/approvals" className="text-primary text-label-large inline-flex min-h-12 items-center underline underline-offset-4">
                  {t('inbox.steps.toApprovals')}
                </Link>
                <HelpLink href={`${LINK_HELP}#freigabe`} label={t('inbox.steps.helpApproval')} />
              </div>
            </>
          )}
          {g.step1 === 'done' && (
            <p className="text-body-medium">{reversal ? t('inbox.steps.reverseDone', { docNo: reversal.doc_no }) : t('inbox.steps.reverseDonePlain')}</p>
          )}
          {g.step1 === 'closed' && <p className="text-body-medium">{t('inbox.steps.closed')}</p>}
        </Step>
        {g.kind === 'changed' ? (
          <Step n={2} title={t('inbox.steps.bookTitle')} state={step2}>
            <p className="text-body-medium">{t(step2 === 'open' ? 'inbox.steps.bookOpen' : 'inbox.steps.bookLocked')}</p>
          </Step>
        ) : (
          <Step n={2} title={t('inbox.steps.linkTitle')} state={step2}>
            <p className="text-body-medium" data-inbox-step-link-text="">
              {step2 !== 'open'
                ? t('inbox.steps.linkLocked')
                : reversal
                  ? t('inbox.steps.linkOpen', { docNo: reversal.doc_no })
                  : t('inbox.steps.linkOpenPlain')}
            </p>
            {step2 === 'open' && reversal && (
              <ul className="w-full" data-inbox-step-reversal="">
                <EntryCard e={reversal} onLink={decide ? () => setLinking(true) : undefined} />
              </ul>
            )}
          </Step>
        )}
      </ol>
      {decide ? (
        <div className="flex flex-col items-start gap-1">
          <Button asChild variant="ghost" className="-ms-3">
            <Link to={backTo}>{t('inbox.steps.later')}</Link>
          </Button>
          <p className="text-body-small text-on-surface-variant">{t('inbox.steps.laterHint')}</p>
        </div>
      ) : (
        <p className="text-body-medium text-on-surface-variant" data-inbox-steps-read="">
          {t('inbox.steps.readOnly')}
        </p>
      )}
      {reversing && booked && today && (
        <ReverseDialog
          entry={booked}
          today={today}
          defaultReason={t(g.kind === 'changed' ? 'inbox.steps.reasonChanged' : 'inbox.steps.reasonReversed', { source: name })}
          inbox
          onClose={() => setReversing(false)}
          onDone={reversed}
        />
      )}
      <LinkConfirm
        p={p}
        source={source}
        entry={linking && reversal ? reversal : null}
        onClose={() => setLinking(false)}
        onDone={onLinked}
        onFailed={(e) => {
          setLinking(false);
          onFailed(e);
        }}
      />
    </section>
  );
}
