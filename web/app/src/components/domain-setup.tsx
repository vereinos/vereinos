import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { CircleCheck, Clock, Copy, ExternalLink, Info, ShieldCheck, ShieldOff, TriangleAlert } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { ApiError } from '@/lib/auth';
import {
  checkDomain,
  DOCS_CONFIGURATION,
  DOCS_TLS_SETUP,
  getDomain,
  PROVIDER_GUIDES,
  reasonKey,
  stateKey,
  type CheckOutcome,
  type Domain,
  type DomainCheck,
  type HostStatus,
} from '@/lib/domain';
import { useApiError } from '@/lib/use-api-error';
import { formatDateTime } from './invite-dialog';
import { wrapButtonClass } from './wrap-button';

type Load = { state: 'loading' } | { state: 'forbidden' } | { state: 'error' } | { state: 'ready'; domain: Domain };

type Check =
  | { state: 'idle' }
  | { state: 'running' }
  | { state: 'done'; result: DomainCheck }
  | { state: 'wait'; seconds: number }
  | { state: 'error' };

const sectionClass = 'flex flex-col gap-3';
const linkClass =
  'rounded-small text-primary underline underline-offset-4 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring';
const summaryClass =
  'flex min-h-12 cursor-pointer items-center rounded-small px-3 text-title-small hover:bg-on-surface/8 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring';
const monoClass = 'font-mono text-body-medium break-all';

// The core allows one check per account every 10 seconds.
const AUTO_CHECK_GAP_MS = 10_000;
let lastAutoCheck = -Infinity;

/** Forgets the last automatic check; for tests. */
export function resetAutoCheck() {
  lastAutoCheck = -Infinity;
}

/**
 * The DNS records of the server with its real addresses, a self-test of
 * the records and the certificate state, in plain language. Used in the
 * setup wizard and on the settings page. It changes nothing: switching TLS
 * on stays in the configuration. The check runs on opening and on request,
 * never in intervals.
 */
export function DomainSetup({ inWizard = false }: { inWizard?: boolean }) {
  const { t } = useTranslation();
  const onError = useApiError();
  const [load, setLoad] = useState<Load>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [check, setCheck] = useState<Check>({ state: 'idle' });
  const alive = useRef(true);
  const autoChecked = useRef(false);

  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);

  const runCheck = useCallback(async () => {
    setCheck({ state: 'running' });
    try {
      const result = await checkDomain();
      if (alive.current) setCheck({ state: 'done', result });
    } catch (err) {
      if (!alive.current) return;
      if (err instanceof ApiError && err.status === 429) {
        setCheck({ state: 'wait', seconds: err.retryAfter ?? 10 });
        return;
      }
      if (onError(err) !== 'unauthenticated') setCheck({ state: 'error' });
    }
  }, [onError]);

  useEffect(() => {
    const controller = new AbortController();
    setLoad({ state: 'loading' });
    getDomain(controller.signal).then(
      (domain) => {
        if (controller.signal.aborted) return;
        setLoad({ state: 'ready', domain });
        // Checked once on opening; not repeated by itself, nor when the
        // step opens again within the wait of the core between two checks.
        if (!domain.hostIsIP && !autoChecked.current && Date.now() - lastAutoCheck >= AUTO_CHECK_GAP_MS) {
          autoChecked.current = true;
          lastAutoCheck = Date.now();
          void runCheck();
        }
      },
      (err: unknown) => {
        if (controller.signal.aborted) return;
        const problem = onError(err);
        if (problem !== 'unauthenticated') setLoad({ state: problem === 'forbidden' ? 'forbidden' : 'error' });
      },
    );
    return () => controller.abort();
  }, [attempt, onError, runCheck]);

  // After a 429 the button waits as long as the core asked.
  useEffect(() => {
    if (check.state !== 'wait') return;
    const timer = setTimeout(() => setCheck({ state: 'idle' }), check.seconds * 1000);
    return () => clearTimeout(timer);
  }, [check]);

  if (load.state === 'loading') {
    return (
      <p role="status" className="text-body-large">
        {t('domain.loading')}
      </p>
    );
  }
  if (load.state === 'forbidden') {
    return (
      <p role="note" className="flex gap-3 rounded-large bg-surface-container-low p-4 text-body-large">
        <Info aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
        <span>{t(inWizard ? 'domain.forbiddenWizard' : 'domain.forbidden')}</span>
      </p>
    );
  }
  if (load.state === 'error') {
    return (
      <div className="flex flex-col items-start gap-3">
        <p role="alert" className="text-body-large">
          {t('domain.error')}
        </p>
        <Button type="button" variant="outline" className={wrapButtonClass} onClick={() => setAttempt((n) => n + 1)}>
          {t('domain.retry')}
        </Button>
      </div>
    );
  }

  const { domain } = load;
  if (domain.hostIsIP) {
    return (
      <section aria-labelledby="domain-ip-title" className={sectionClass}>
        <h2 id="domain-ip-title" className="text-title-large">
          {t('domain.ip.title')}
        </h2>
        <p className="text-body-large">{t('domain.ip.text', { host: domain.host })}</p>
        <p className="text-body-large">
          <ExternalDoc href={DOCS_CONFIGURATION}>{t('domain.ip.link')}</ExternalDoc>
        </p>
      </section>
    );
  }

  return (
    <div className="flex flex-col gap-8">
      <Records domain={domain} />
      <CheckSection domain={domain} check={check} onCheck={() => void runCheck()} />
      <TLSSection domain={domain} />
      <Guides host={domain.host} />
    </div>
  );
}

function ExternalDoc({ href, children }: { href: string; children: ReactNode }) {
  const { t } = useTranslation();
  return (
    <a href={href} target="_blank" rel="noopener noreferrer" referrerPolicy="no-referrer" className={linkClass}>
      {children}
      <ExternalLink aria-hidden="true" className="ml-1 inline size-4 align-text-bottom" />
      <span className="sr-only">{` (${t('domain.newTab')})`}</span>
    </a>
  );
}

/** A status line: never colour alone, always an icon and text. */
function Status({ ok, children }: { ok: boolean; children: ReactNode }) {
  const Icon = ok ? CircleCheck : TriangleAlert;
  return (
    <p className="flex gap-3 text-body-large">
      <Icon aria-hidden="true" className={cn('mt-0.5 size-5 shrink-0', ok ? 'text-primary' : 'text-error')} />
      <span>{children}</span>
    </p>
  );
}

function Records({ domain }: { domain: Domain }) {
  const { t } = useTranslation();
  const [copied, setCopied] = useState('');
  const wildcard = `*.${domain.host}`;
  const noIPv4 = domain.addrs.v4.length === 0;
  // Behind NAT the public IPv4 address is not on the server: rows without a value to copy.
  const rows: { type: string; name: string; value: string | null }[] = [
    ...(noIPv4
      ? [
          { type: 'A', name: domain.host, value: null },
          { type: 'A', name: wildcard, value: null },
        ]
      : []),
    ...domain.records,
  ];

  async function copy(type: string, name: string, value: string) {
    try {
      await navigator.clipboard.writeText(value);
      setCopied(t('domain.records.copied', { type, name }));
    } catch {
      setCopied(t('domain.records.copyFailed'));
    }
  }

  const cell = 'flex flex-col gap-0.5 medium:table-cell medium:py-3 medium:pr-4 medium:align-middle';
  const label = 'text-label-medium text-on-surface-variant medium:hidden';

  return (
    <section aria-labelledby="domain-records-title" className={sectionClass}>
      <h2 id="domain-records-title" className="text-title-large">
        {t('domain.records.title')}
      </h2>
      <p className="text-body-large">{t('domain.records.intro')}</p>
      <p className="text-body-medium text-on-surface-variant">{t('domain.records.explain')}</p>
      {noIPv4 && (
        <p role="note" className="flex gap-3 rounded-medium bg-tertiary-container p-3 text-body-medium text-on-tertiary-container">
          <Info aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
          <span>{t('domain.records.nat')}</span>
        </p>
      )}
      <table className="block w-full medium:table medium:border-collapse">
        <caption className="sr-only">{t('domain.records.caption', { host: domain.host })}</caption>
        <thead className="hidden medium:table-header-group">
          <tr className="border-b border-outline-variant text-left text-label-large text-on-surface-variant">
            <th scope="col" className="py-2 pr-4">
              {t('domain.records.type')}
            </th>
            <th scope="col" className="py-2 pr-4">
              {t('domain.records.name')}
            </th>
            <th scope="col" className="py-2 pr-4">
              {t('domain.records.value')}
            </th>
            <th scope="col" className="py-2">
              <span className="sr-only">{t('domain.records.action')}</span>
            </th>
          </tr>
        </thead>
        <tbody className="flex flex-col gap-3 medium:table-row-group">
          {rows.map((r) => (
            <tr
              key={`${r.type} ${r.name} ${r.value ?? ''}`}
              className="flex flex-col gap-2 rounded-medium bg-surface-container-low p-3 medium:table-row medium:rounded-none medium:border-b medium:border-outline-variant medium:bg-transparent medium:p-0"
            >
              <td className={cell}>
                <span className={label}>{t('domain.records.type')}</span>
                <span className="font-mono text-body-medium">{r.type}</span>
              </td>
              <td className={cell}>
                <span className={label}>{t('domain.records.name')}</span>
                <span className={monoClass} translate="no">
                  {r.name}
                </span>
              </td>
              <td className={cell}>
                <span className={label}>{t('domain.records.value')}</span>
                {r.value === null ? (
                  <span className="text-body-medium">{t('domain.records.providerIP')}</span>
                ) : (
                  <span className={monoClass} translate="no">
                    {r.value}
                  </span>
                )}
              </td>
              <td className={cn(cell, 'medium:py-2')}>
                {r.value !== null && (
                  <Button
                    type="button"
                    variant="outline"
                    className={cn(wrapButtonClass, 'self-start')}
                    aria-label={t('domain.records.copyLabel', { type: r.type, name: r.name })}
                    onClick={() => void copy(r.type, r.name, r.value!)}
                  >
                    <Copy aria-hidden="true" />
                    {t('domain.records.copy')}
                  </Button>
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      <p aria-live="polite" className="text-body-medium text-on-surface-variant empty:hidden">
        {copied}
      </p>
      {domain.addrs.v6.length > 0 && <p className="text-body-medium text-on-surface-variant">{t('domain.records.ipv6')}</p>}
      <p className="text-body-medium text-on-surface-variant">{t('domain.records.hint', { host: domain.host })}</p>
    </section>
  );
}

function CheckSection({ domain, check, onCheck }: { domain: Domain; check: Check; onCheck: () => void }) {
  const { t } = useTranslation();
  const locked = check.state === 'running' || check.state === 'wait';
  const wildcard = `*.${domain.host}`;

  function outcome(name: string, o: CheckOutcome, mode: DomainCheck['mode'], isWildcard: boolean) {
    if (o.reason === 'ok') return <Status ok>{t('domain.check.ok', { name })}</Status>;
    const text =
      isWildcard && o.reason === 'dns_missing'
        ? t('domain.check.wildcardMissing', { name })
        : `${t('domain.check.problem', { name })} ${t(reasonKey(o.reason))}`;
    return (
      <Status ok={false}>
        {text}
        {o.addrs.length > 0 && (
          <>
            {' '}
            {t('domain.check.addrs')}{' '}
            <span className={monoClass} translate="no">
              {o.addrs.join(', ')}
            </span>
          </>
        )}
        {mode === 'dns' && o.reason === 'dns_other_host' && ` ${t('domain.check.proxy')}`}
      </Status>
    );
  }

  return (
    <section aria-labelledby="domain-check-title" className={sectionClass}>
      <h2 id="domain-check-title" className="text-title-large">
        {t('domain.check.title')}
      </h2>
      <p className="text-body-large">{t(domain.tls === 'off' ? 'domain.check.introDNS' : 'domain.check.intro')}</p>
      <div aria-live="polite" aria-atomic="true" className="flex flex-col gap-2">
        {check.state === 'running' && <p className="text-body-large">{t('domain.check.running')}</p>}
        {check.state === 'wait' && (
          <Status ok={false}>{t('domain.check.wait', { count: check.seconds })}</Status>
        )}
        {check.state === 'error' && <Status ok={false}>{t('domain.check.error')}</Status>}
        {check.state === 'done' && (
          <>
            {outcome(domain.host, check.result.host, check.result.mode, false)}
            {outcome(wildcard, check.result.wildcard, check.result.mode, true)}
          </>
        )}
      </div>
      <Button
        type="button"
        variant="outline"
        className={cn(wrapButtonClass, 'self-start')}
        aria-disabled={locked || undefined}
        onClick={() => {
          if (!locked) onCheck();
        }}
      >
        {t('domain.check.button')}
      </Button>
    </section>
  );
}

function TLSSection({ domain }: { domain: Domain }) {
  const { t } = useTranslation();
  if (domain.tls === 'off') {
    return (
      <section aria-labelledby="domain-tls-title" className={sectionClass}>
        <h2 id="domain-tls-title" className="text-title-large">
          {t('domain.tls.title')}
        </h2>
        <p className="flex gap-3 text-body-large">
          <ShieldOff aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
          <span>
            {t('domain.tls.off')} <ExternalDoc href={DOCS_TLS_SETUP}>{t('domain.tls.offLink')}</ExternalDoc>
          </span>
        </p>
      </section>
    );
  }
  const core = domain.hosts.find((h) => h.host === domain.host);
  const active = core?.state === 'valid';
  return (
    <section aria-labelledby="domain-tls-title" className={sectionClass}>
      <h2 id="domain-tls-title" className="text-title-large">
        {t('domain.tls.title')}
      </h2>
      <p className="flex gap-3 text-body-large">
        {active ? (
          <ShieldCheck aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-primary" />
        ) : (
          <Clock aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
        )}
        <span>{t(active ? 'domain.tls.active' : 'domain.tls.waiting', { host: domain.host })}</span>
      </p>
      {domain.hosts.length === 0 ? (
        <p className="text-body-medium text-on-surface-variant">{t('domain.tls.none')}</p>
      ) : (
        <ul className="flex flex-col gap-3">
          {domain.hosts.map((h) => (
            <HostItem key={h.host} host={h} />
          ))}
        </ul>
      )}
    </section>
  );
}

function HostItem({ host: h }: { host: HostStatus }) {
  const { t, i18n } = useTranslation();
  const valid = h.state === 'valid';
  const lines: string[] = [];
  if (h.reason && h.reason !== 'ok') lines.push(t(reasonKey(h.reason)));
  if (h.state === 'paused') lines.push(t('domain.tls.paused', { host: h.host }));
  if (h.state === 'pending' && !h.reason) lines.push(t('domain.tls.firstAttempt'));
  return (
    <li className="flex flex-col gap-1 rounded-medium bg-surface-container-low p-3">
      <span className={cn(monoClass, 'text-title-small')} translate="no">
        {h.host}
      </span>
      <Status ok={valid}>{t(stateKey(h.state))}</Status>
      {lines.map((l) => (
        <p key={l} className="text-body-medium">
          {l}
        </p>
      ))}
      {h.validUntil && (
        <p className="text-body-medium text-on-surface-variant">
          {t('domain.tls.validUntil', { date: formatDateTime(h.validUntil, i18n.language) })}
        </p>
      )}
      {h.nextAttempt && (
        <p className="text-body-medium text-on-surface-variant">
          {t('domain.tls.nextAttempt', { date: formatDateTime(h.nextAttempt, i18n.language) })}
        </p>
      )}
    </li>
  );
}

function Guides({ host }: { host: string }) {
  const { t } = useTranslation();
  return (
    <section aria-labelledby="domain-guides-title" className={sectionClass}>
      <h2 id="domain-guides-title" className="text-title-large">
        {t('domain.guides.title')}
      </h2>
      <p className="text-body-medium text-on-surface-variant">{t('domain.guides.intro')}</p>
      <div className="flex flex-col gap-1">
        {PROVIDER_GUIDES.map((g) => (
          <details key={g.id} className="rounded-medium bg-surface-container-low">
            <summary className={summaryClass}>{g.name}</summary>
            <div className="flex flex-col gap-2 px-3 pb-3">
              <p className="text-body-medium">{t(`domain.guides.${g.id}`, { host })}</p>
              <p className="text-body-medium">
                <ExternalDoc href={g.url}>{t('domain.guides.link', { provider: g.name })}</ExternalDoc>
              </p>
            </div>
          </details>
        ))}
      </div>
    </section>
  );
}
