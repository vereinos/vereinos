import { useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowLeft, Info } from 'lucide-react';
import { type ReactNode, useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useLocation, useParams, useSearchParams } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { InboxEntry } from '@/components/inbox-entry';
import { InboxError } from '@/components/inbox-error';
import { InboxFilters, InboxList } from '@/components/inbox-list';
import { FetchProgress, FetchResults, SourceCard } from '@/components/inbox-sources';
import { ConnectWizard } from '@/components/inbox-wizard';
import { Message } from '@/components/message';
import { HelpLink, PageHeader } from '@/components/page';
import { Empty, ErrorView, Loading, statusOf } from '@/components/states';
import {
  coreSourceOf,
  DECIDE_HELP,
  filterOf,
  filterParams,
  INBOX_HELP,
  inboxApi,
  inboxKeys,
  mayDecide,
  sourceName,
  useInboxSources,
} from '@/lib/inbox';
import { clearDraft, dismissWizard, saveDraft, undismissWizard, type WizardDraft, wizardDismissed, wizardDraft } from '@/lib/inbox-hint';
import { usePermissions } from '@/lib/rights';
import type { FetchResult } from '@/types';

/** A message the entry page leaves for the list after a decision. */
interface Done {
  done?: string;
}

/**
 * The ledger inbox (/inbox, finanzen.lesen): the connected sources with
 * their state, the proposals with filters in the address, and for those
 * who decide (finanzen.buchen as well) the wizard "Quelle anschließen"
 * and "Jetzt abholen". The app keeps it from a sub cash box.
 */
export function InboxPage() {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const may = usePermissions();
  const decide = mayDecide(may);
  const sources = useInboxSources();
  const qc = useQueryClient();
  const location = useLocation();
  const [params, setParams] = useSearchParams();
  const filter = filterOf(params);
  const [wizard, setWizard] = useState<'auto' | 'open' | 'closed'>('auto');
  const [notNow, setNotNow] = useState(wizardDismissed);
  const [draft, setDraft] = useState<WizardDraft | null>(wizardDraft);
  const [connected, setConnected] = useState<{ module: string; name: string } | null>(null);
  const [results, setResults] = useState<FetchResult[] | null>(null);
  const [again, setAgain] = useState<string | undefined>(undefined);
  const [error, setError] = useState<unknown>(null);
  const [fetching, setFetching] = useState(false);
  const [cutoffDone, setCutoffDone] = useState<{ text: string; module: string; name: string } | null>(null);
  const [disconnectDone, setDisconnectDone] = useState<string | null>(null);
  const running = useRef(false);
  const done = (location.state as Done | null)?.done ?? null;
  const loaded = sources.isSuccess;

  // A link to a source (#quelle-<module>, from a proposal before the cutoff) scrolls to its card.
  useEffect(() => {
    if (loaded && location.hash.startsWith('#quelle-')) document.getElementById(location.hash.slice(1))?.scrollIntoView();
  }, [loaded, location.hash]);

  const header = (actions?: ReactNode) => (
    <PageHeader title={t('inbox.title')} subtitle={t('inbox.subtitle')} help={`${INBOX_HELP}#quellen`} helpLabel={t('inbox.help')} actions={actions} />
  );
  if (sources.isPending) {
    return (
      <>
        {header()}
        <Loading />
      </>
    );
  }
  if (sources.isError) {
    return (
      <>
        {header()}
        <ErrorView error={sources.error} retry={() => void sources.refetch()} />
      </>
    );
  }
  const data = sources.data;
  const none = data.sources.length === 0;
  // A disconnected source is connected again with the same wizard.
  const disconnected = data.sources.filter((s) => s.disconnected_at);
  const offerable = [...data.available, ...disconnected.map(coreSourceOf)];
  const fetchable = data.sources.some((s) => !s.disconnected_at);
  // A draft of "Später" counts while its source can still be connected.
  const resumable = draft !== null && (draft.module === '' || offerable.some((a) => a.module === draft.module)) ? draft : null;
  const wizardOpen = decide && offerable.length > 0 && (wizard === 'open' || (wizard === 'auto' && none && !notNow && !resumable));
  const names = (module: string) => sourceName(data.sources.find((s) => s.module === module)?.name, module, lang);

  const fetchNow = async (module?: string) => {
    if (running.current) return;
    running.current = true;
    setFetching(true);
    setError(null);
    setResults(null);
    setConnected(null);
    setCutoffDone(null);
    setDisconnectDone(null);
    try {
      setResults(await inboxApi.fetch(module));
      setAgain(module);
    } catch (e) {
      setError(e);
    } finally {
      running.current = false;
      setFetching(false);
      await qc.invalidateQueries({ queryKey: inboxKeys.all });
    }
  };
  const openWizard = (fromHeader = false) => {
    if (fromHeader) {
      undismissWizard();
      setNotNow(false);
    }
    setConnected(null);
    setResults(null);
    setError(null);
    setCutoffDone(null);
    setDisconnectDone(null);
    setWizard('open');
  };
  // "Wieder anschließen": the wizard at the cutoff, with the source and its cutoff so far.
  const reconnect = (module: string, cutoff: string) => {
    setDraft({ module, cutoff });
    openWizard();
  };

  const actions = decide && (
    <>
      {fetchable && (
        <Button disabled={fetching} onClick={() => void fetchNow()}>
          {t('inbox.fetchAll')}
        </Button>
      )}
      {!wizardOpen && offerable.length > 0 && (!none || (notNow && !resumable)) && (
        <Button variant="outline" onClick={() => openWizard(true)}>
          {t('inbox.connect')}
        </Button>
      )}
    </>
  );

  const laterSource = resumable?.module ? offerable.find((a) => a.module === resumable.module) : undefined;
  const laterText = laterSource ? t('inbox.later.textSource', { name: sourceName(laterSource.name, laterSource.module, lang) }) : t('inbox.later.text');
  let body;
  if (wizardOpen) {
    body = (
      <ConnectWizard
        key={resumable?.module ?? ''}
        available={offerable}
        disconnected={disconnected.map((s) => s.module)}
        cutoffDefault={data.cutoff_default}
        draft={resumable}
        onConnected={(src, name) => {
          clearDraft();
          setDraft(null);
          setWizard('closed');
          setConnected({ module: src.module, name });
          void qc.invalidateQueries({ queryKey: inboxKeys.all });
        }}
        onLater={(d) => {
          saveDraft(d);
          setDraft(d);
          setWizard('closed');
        }}
        onNotNow={() => {
          dismissWizard();
          setNotNow(true);
          setDraft(null);
          setWizard('closed');
        }}
      />
    );
  } else if (none) {
    if (!decide) body = <Empty title={t('inbox.empty.title')} text={t('inbox.empty.readOnly')} />;
    else if (data.available.length === 0) body = <Empty title={t('inbox.empty.title')} text={t('inbox.empty.noneAvailable')} />;
    else if (resumable) {
      body = (
        <div data-inbox-hint="later">
          <Empty title={t('inbox.empty.title')} text={laterText}>
            <Button onClick={() => openWizard()}>{t('inbox.later.resume')}</Button>
          </Empty>
        </div>
      );
    } else if (notNow) {
      body = (
        <p className="text-body-large" data-inbox-hint="line">
          {t('inbox.empty.line')}
        </p>
      );
    } else {
      body = (
        <div data-inbox-hint="card">
          <Empty title={t('inbox.empty.title')} text={t('inbox.empty.text')}>
            <Button onClick={() => openWizard()}>{t('inbox.connect')}</Button>
          </Empty>
        </div>
      );
    }
  } else {
    body = (
      <>
        {decide && resumable && (
          <Alert role="status" className="flex-col" data-inbox-hint="later">
            <div className="flex items-start gap-3">
              <Info aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
              <AlertDescription>{laterText}</AlertDescription>
            </div>
            <Button variant="outline" className="self-start" onClick={() => openWizard()}>
              {t('inbox.later.resume')}
            </Button>
          </Alert>
        )}
        <section aria-labelledby="inbox-sources" className="flex flex-col gap-3">
          <div className="flex flex-nowrap items-center gap-1">
            <h2 id="inbox-sources" className="text-title-large">
              {t('inbox.sources.title')}
            </h2>
            <HelpLink href={`${INBOX_HELP}#quellen`} iconOnly className="shrink-0" />
          </div>
          <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
            {data.sources.map((src) => (
              <SourceCard
                key={src.module}
                src={src}
                fetching={fetching}
                onFetch={decide ? () => void fetchNow(src.module) : undefined}
                onCutoff={
                  decide
                    ? {
                        done: (text) => {
                          setError(null);
                          setResults(null);
                          setCutoffDone({ text, module: src.module, name: names(src.module) });
                        },
                        error: (e) => {
                          setCutoffDone(null);
                          setError(e);
                        },
                      }
                    : undefined
                }
                onDisconnect={
                  decide
                    ? {
                        done: (text) => {
                          setError(null);
                          setResults(null);
                          setCutoffDone(null);
                          setDisconnectDone(text);
                        },
                        error: (e) => {
                          setDisconnectDone(null);
                          setError(e);
                        },
                      }
                    : undefined
                }
                onReconnect={decide ? () => reconnect(src.module, src.cutoff_on) : undefined}
              />
            ))}
          </div>
        </section>
        <section aria-labelledby="inbox-list" className="flex flex-col gap-3">
          <div className="flex flex-nowrap items-center gap-1">
            <h2 id="inbox-list" className="text-title-large">
              {t('inbox.list.title')}
            </h2>
            <HelpLink href={DECIDE_HELP} iconOnly label={t('inbox.entry.help')} className="shrink-0" />
          </div>
          <InboxFilters filter={filter} sources={data.sources} setFilter={(f) => setParams(filterParams(f), { replace: true })} />
          <InboxList filter={filter} names={names} onReset={() => setParams({}, { replace: true })} />
        </section>
      </>
    );
  }

  return (
    <div className="flex flex-col gap-4">
      {header(actions || undefined)}
      {!decide && <p className="text-body-medium text-on-surface-variant">{t('inbox.readOnly')}</p>}
      {done && <Message text={done} />}
      {cutoffDone && (
        <Message text={cutoffDone.text} focus>
          <Button variant="outline" disabled={fetching} aria-label={t('inbox.sources.fetchLabel', { name: cutoffDone.name })} onClick={() => void fetchNow(cutoffDone.module)}>
            {t('inbox.sources.fetch')}
          </Button>
        </Message>
      )}
      {disconnectDone && <Message text={disconnectDone} focus />}
      {connected && (
        <Message text={t('inbox.wizard.done', { name: connected.name })} focus>
          <Button disabled={fetching} onClick={() => void fetchNow(connected.module)}>
            {t('inbox.wizard.fetchNow')}
          </Button>
        </Message>
      )}
      {fetching && <FetchProgress />}
      <InboxError error={error} />
      {results && <FetchResults results={results} names={names} fetching={fetching} onAgain={() => void fetchNow(again)} />}
      {body}
    </div>
  );
}

/** The page of one proposal (/inbox/:n); unknown n says "nicht gefunden". */
export function InboxEntryPage() {
  const { t } = useTranslation();
  const may = usePermissions();
  const location = useLocation();
  const n = Number(useParams().n);
  const valid = Number.isSafeInteger(n) && n > 0;
  const proposal = useQuery({ queryKey: inboxKeys.proposal(n), queryFn: () => inboxApi.proposal(n), enabled: valid, gcTime: 0, staleTime: 0 });
  const sources = useInboxSources();
  const back = (location.state as { back?: string } | null)?.back ?? '';
  const backTo = `/inbox${back.startsWith('?') ? back : ''}`;
  const backLink = (
    <Button asChild variant="ghost" className="-ms-3 self-start">
      <Link to={backTo}>
        <ArrowLeft aria-hidden="true" />
        {t('inbox.entry.back')}
      </Link>
    </Button>
  );
  const header = <PageHeader title={t('inbox.entry.title')} subtitle={proposal.data?.text} help={DECIDE_HELP} helpLabel={t('inbox.entry.help')} />;
  let body;
  if (!valid || (proposal.isError && statusOf(proposal.error) === 404)) {
    body = <Empty title={t('inbox.entry.notFound')} text={t('inbox.entry.notFoundText')} />;
  } else if (proposal.isPending) body = <Loading />;
  else if (proposal.isError) body = <ErrorView error={proposal.error} retry={() => void proposal.refetch()} />;
  else {
    body = (
      <InboxEntry
        p={proposal.data}
        source={sources.data?.sources.find((s) => s.module === proposal.data.source)}
        decide={mayDecide(may)}
        backTo={backTo}
        onReload={async () => (await proposal.refetch()).data}
      />
    );
  }
  return (
    <div className="flex flex-col gap-4">
      {backLink}
      {header}
      {body}
    </div>
  );
}
