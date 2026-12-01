import { useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowLeft } from 'lucide-react';
import { type ReactNode, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useLocation, useParams, useSearchParams } from 'react-router';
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
import { dismissWizard, wizardDismissed } from '@/lib/inbox-hint';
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
  const [connected, setConnected] = useState<{ module: string; name: string } | null>(null);
  const [results, setResults] = useState<FetchResult[] | null>(null);
  const [again, setAgain] = useState<string | undefined>(undefined);
  const [error, setError] = useState<unknown>(null);
  const [fetching, setFetching] = useState(false);
  const running = useRef(false);
  const done = (location.state as Done | null)?.done ?? null;

  const header = (actions?: ReactNode) => (
    <PageHeader title={t('inbox.title')} subtitle={t('inbox.subtitle')} help={`${INBOX_HELP}#quellen`} actions={actions} />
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
  const wizardOpen = decide && data.available.length > 0 && (wizard === 'open' || (wizard === 'auto' && none && !notNow));
  const names = (module: string) => sourceName(data.sources.find((s) => s.module === module)?.name, module, lang);

  const fetchNow = async (module?: string) => {
    if (running.current) return;
    running.current = true;
    setFetching(true);
    setError(null);
    setResults(null);
    setConnected(null);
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
  const openWizard = () => {
    setConnected(null);
    setResults(null);
    setError(null);
    setWizard('open');
  };

  const actions = decide && (
    <>
      {!none && (
        <Button disabled={fetching} onClick={() => void fetchNow()}>
          {t('inbox.fetchAll')}
        </Button>
      )}
      {!none && !wizardOpen && data.available.length > 0 && (
        <Button variant="outline" onClick={openWizard}>
          {t('inbox.connect')}
        </Button>
      )}
    </>
  );

  let body;
  if (wizardOpen) {
    body = (
      <ConnectWizard
        available={data.available}
        cutoffDefault={data.cutoff_default}
        onConnected={(src, name) => {
          setWizard('closed');
          setConnected({ module: src.module, name });
          void qc.invalidateQueries({ queryKey: inboxKeys.all });
        }}
        onLater={() => setWizard('closed')}
        onNotNow={() => {
          if (none) {
            dismissWizard();
            setNotNow(true);
          }
          setWizard('closed');
        }}
      />
    );
  } else if (none) {
    if (!decide) body = <Empty title={t('inbox.empty.title')} text={t('inbox.empty.readOnly')} />;
    else if (data.available.length === 0) body = <Empty title={t('inbox.empty.title')} text={t('inbox.empty.noneAvailable')} />;
    else if (notNow) {
      body = (
        <div className="flex flex-wrap items-center gap-3" data-inbox-hint="line">
          <p className="text-body-large">{t('inbox.empty.line')}</p>
          <Button variant="outline" onClick={openWizard}>
            {t('inbox.connect')}
          </Button>
        </div>
      );
    } else {
      body = (
        <div data-inbox-hint="card">
          <Empty title={t('inbox.empty.title')} text={t('inbox.empty.text')}>
            <Button onClick={openWizard}>{t('inbox.connect')}</Button>
          </Empty>
        </div>
      );
    }
  } else {
    body = (
      <>
        <section aria-labelledby="inbox-sources" className="flex flex-col gap-3">
          <div className="flex flex-nowrap items-center gap-1">
            <h2 id="inbox-sources" className="text-title-large">
              {t('inbox.sources.title')}
            </h2>
            <HelpLink href={`${INBOX_HELP}#quellen`} iconOnly className="shrink-0" />
          </div>
          <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
            {data.sources.map((src) => (
              <SourceCard key={src.module} src={src} fetching={fetching} onFetch={decide ? () => void fetchNow(src.module) : undefined} />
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
  const header = <PageHeader title={t('inbox.entry.title')} subtitle={proposal.data?.text} help={DECIDE_HELP} />;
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
