import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { CircleCheck, CircleHelp, Clock, Copy, ExternalLink, Info, ShieldCheck, ShieldOff, TriangleAlert } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { ApiError } from '@/lib/auth';
import {
  checkDomain,
  getDomain,
  PROVIDER_GUIDES,
  reasonKey,
  RESTART_COMMAND,
  retryCommand,
  SET_TLS_COMMAND,
  setPublicURLCommand,
  stateKey,
  UNSET_ADDR_COMMAND,
  type CheckOutcome,
  type Domain,
  type DomainCheck,
  type HostStatus,
} from '@/lib/domain';
import { helpHref } from '@/lib/help';
import { useApiError } from '@/lib/use-api-error';
import { formatDateTime } from './invite-dialog';
import { wrapButtonClass } from './wrap-button';

type Load = { state: 'loading' } | { state: 'forbidden' } | { state: 'error' } | { state: 'ready'; domain: Domain };

type Check =
  | { state: 'idle' }
  | { state: 'running' }
  | { state: 'done'; result: DomainCheck }
  // After a 429: locked until `until` (ms since the epoch); `busy` when another check was running.
  | { state: 'wait'; seconds: number; until: number; busy: boolean }
  // The wait is over: said so, the button works again.
  | { state: 'again' }
  | { state: 'error' };

const sectionClass = 'flex flex-col gap-3';
const linkClass =
  'rounded-small text-primary underline underline-offset-4 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring';
const summaryClass =
  'flex min-h-12 cursor-pointer items-center rounded-small px-3 text-title-small hover:bg-on-surface/8 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring';
const monoClass = 'font-mono text-body-medium break-all';
const stepsClass = 'flex list-decimal flex-col gap-3 pl-6 text-body-large marker:text-on-surface-variant';
// Inside the <li>, never on it: a flex <li> is no list item and loses its number.
const stepClass = 'flex flex-col gap-2';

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
 * on stays in the configuration, so the steps for it are shown here. The
 * check runs on opening and on request, never in intervals.
 */
export function DomainSetup({ inWizard = false, onForbidden }: { inWizard?: boolean; onForbidden?: () => void }) {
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
        const seconds = Math.max(1, err.retryAfter ?? 10);
        setCheck({ state: 'wait', seconds, until: Date.now() + seconds * 1000, busy: err.code === 'busy' });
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

  // Outside the wizard the page shows Forbidden instead (onForbidden).
  const forbidden = load.state === 'forbidden';
  useEffect(() => {
    if (forbidden && !inWizard) onForbidden?.();
  }, [forbidden, inWizard, onForbidden]);

  // After a 429 the button waits as long as the core asked, then says it works again.
  useEffect(() => {
    if (check.state !== 'wait') return;
    const timer = setTimeout(() => setCheck({ state: 'again' }), Math.max(0, check.until - Date.now()));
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
    if (!inWizard) return null;
    return (
      <p role="note" className="flex gap-3 rounded-large bg-surface-container-low p-4 text-body-large">
        <Info aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
        <span>{t('domain.forbiddenWizard')}</span>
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
  if (domain.hostIsIP) return <NoDomain domain={domain} inWizard={inWizard} />;

  return (
    <div className="flex flex-col gap-8">
      <Records domain={domain} />
      <CheckSection domain={domain} check={check} onCheck={() => void runCheck()} />
      <TLSSection domain={domain} />
      <Guides host={domain.host} />
    </div>
  );
}

/** The steps to a domain when public_url names an IP address. */
function NoDomain({ domain, inWizard }: { domain: Domain; inWizard: boolean }) {
  const { t } = useTranslation();
  const copy = useCopy();
  const ips = domain.addrs.v4;
  return (
    <section aria-labelledby="domain-ip-title" className={sectionClass}>
      <h2 id="domain-ip-title" className="text-title-large">
        {t('domain.ip.title')}
      </h2>
      <p className="text-body-large">{t('domain.ip.text', { host: domain.host })}</p>
      <ol className={stepsClass}>
        <li>{t('domain.ip.steps.get')}</li>
        <li>
          {ips.length > 0 ? (
            <>
              {t('domain.ip.steps.records')}{' '}
              <span className={monoClass} translate="no">
                {ips.join(', ')}
              </span>
            </>
          ) : (
            t('domain.ip.steps.recordsNAT')
          )}
        </li>
        <li>{t('domain.terminal.open')}</li>
        <li>
          <div className={stepClass}>
            <span>{t('domain.ip.steps.set', { placeholder: t('domain.ip.placeholder') })}</span>
            <CodeBlock code={setPublicURLCommand(t('domain.ip.placeholder'))} copy={copy} />
            <span className="text-body-medium text-on-surface-variant">{t('domain.terminal.sudo')}</span>
          </div>
        </li>
        <li>
          <div className={stepClass}>
            <span>{t('domain.ip.steps.restart')}</span>
            <CodeBlock code={RESTART_COMMAND} copy={copy} />
          </div>
        </li>
        <li>{t('domain.ip.steps.done', { placeholder: t('domain.ip.placeholder') })}</li>
      </ol>
      <CopyStatus copy={copy} />
      <HelpLink href={helpHref('konfiguration', 'public-url')}>{t('help.links.publicUrl')}</HelpLink>
      <p className="text-body-medium text-on-surface-variant">{t(inWizard ? 'domain.ip.laterWizard' : 'domain.ip.later')}</p>
    </section>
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

/**
 * A link to a section of the built-in help. It opens in a new tab, so the
 * step keeps its state; the Go test in docs/hilfe checks every target.
 */
function HelpLink({ href, children }: { href: string; children: ReactNode }) {
  const { t } = useTranslation();
  return (
    <p className="text-body-medium">
      <a href={href} target="_blank" rel="noopener noreferrer" className={linkClass}>
        <CircleHelp aria-hidden="true" className="mr-1 inline size-4 align-text-bottom" />
        {children}
        <span className="sr-only">{` (${t('help.newTab')})`}</span>
      </a>
    </p>
  );
}

type Kind = 'ok' | 'problem' | 'info';

/** A status line: never colour alone, always an icon and text. */
function Status({ kind, children }: { kind: Kind; children: ReactNode }) {
  const Icon = kind === 'ok' ? CircleCheck : kind === 'info' ? Info : TriangleAlert;
  return (
    <p className="flex gap-3 text-body-large">
      <Icon
        aria-hidden="true"
        className={cn('mt-0.5 size-5 shrink-0', kind === 'ok' && 'text-primary', kind === 'problem' && 'text-error')}
      />
      <span>{children}</span>
    </p>
  );
}

/** Copying to the clipboard with a message for everyone, also for screen readers. */
function useCopy() {
  const { t } = useTranslation();
  // `n` renews the message node, so the same message is announced again.
  const [message, setMessage] = useState({ text: '', n: 0 });
  const copy = useCallback(
    async (value: string, done: string) => {
      let text: string;
      try {
        await navigator.clipboard.writeText(value);
        text = done;
      } catch {
        text = t('domain.records.copyFailed');
      }
      setMessage((m) => ({ text, n: m.n + 1 }));
    },
    [t],
  );
  return { message, copy };
}

type CopyState = ReturnType<typeof useCopy>;

/** The live region of useCopy: always in the page, so the first message is announced too. */
function CopyStatus({ copy }: { copy: CopyState }) {
  const { text, n } = copy.message;
  return (
    <p role="status" aria-live="polite" className={cn('text-body-medium text-on-surface-variant', !text && 'sr-only')}>
      <span key={n}>{text}</span>
    </p>
  );
}

/** A line to type on the server, with "Kopieren" when `copy` is given. */
function CodeBlock({ code, copy }: { code: string; copy?: CopyState }) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col items-start gap-2 medium:flex-row medium:items-center">
      <pre className="max-w-full rounded-small bg-surface-container-low px-3 py-2 whitespace-pre-wrap" translate="no">
        <code className={monoClass}>{code}</code>
      </pre>
      {copy && (
        <Button
          type="button"
          variant="outline"
          className={wrapButtonClass}
          aria-label={t('domain.code.copyLabel', { code })}
          onClick={() => void copy.copy(code, t('domain.code.copied'))}
        >
          <Copy aria-hidden="true" />
          {t('domain.records.copy')}
        </Button>
      )}
    </div>
  );
}

function Records({ domain }: { domain: Domain }) {
  const { t } = useTranslation();
  const copy = useCopy();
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

  // Explicit roles: on small screens the rows are cards (display: block),
  // which makes some browsers drop the table semantics.
  const cell = 'flex flex-col gap-0.5 medium:table-cell medium:py-3 medium:pr-4 medium:align-middle';
  const label = 'text-label-medium text-on-surface-variant medium:hidden';

  return (
    <section aria-labelledby="domain-records-title" className={sectionClass}>
      <h2 id="domain-records-title" className="text-title-large">
        {t('domain.records.title')}
      </h2>
      <p className="text-body-large">{t('domain.records.intro')}</p>
      <p className="text-body-medium text-on-surface-variant">{t('domain.records.explain')}</p>
      <p className="text-body-medium text-on-surface-variant">{t('domain.records.hint', { host: domain.host })}</p>
      {noIPv4 && (
        <p role="note" className="flex gap-3 rounded-medium bg-tertiary-container p-3 text-body-medium text-on-tertiary-container">
          <Info aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
          <span>{t('domain.records.nat')}</span>
        </p>
      )}
      <table role="table" className="block w-full medium:table medium:border-collapse">
        <caption className="sr-only">{t('domain.records.caption', { host: domain.host })}</caption>
        <thead role="rowgroup" className="hidden medium:table-header-group">
          <tr role="row" className="border-b border-outline-variant text-left text-label-large text-on-surface-variant">
            <th role="columnheader" scope="col" className="py-2 pr-4">
              {t('domain.records.type')}
            </th>
            <th role="columnheader" scope="col" className="py-2 pr-4">
              {t('domain.records.name')}
            </th>
            <th role="columnheader" scope="col" className="py-2 pr-4">
              {t('domain.records.value')}
            </th>
            <th role="columnheader" scope="col" className="py-2">
              <span className="sr-only">{t('domain.records.action')}</span>
            </th>
          </tr>
        </thead>
        <tbody role="rowgroup" className="flex flex-col gap-3 medium:table-row-group">
          {rows.map((r) => (
            <tr
              role="row"
              key={`${r.type} ${r.name} ${r.value ?? ''}`}
              className="flex flex-col gap-2 rounded-medium bg-surface-container-low p-3 medium:table-row medium:rounded-none medium:border-b medium:border-outline-variant medium:bg-transparent medium:p-0"
            >
              <td role="cell" className={cell}>
                <span className={label}>{t('domain.records.type')}</span>
                <span className="font-mono text-body-medium">{r.type}</span>
              </td>
              <td role="cell" className={cell}>
                <span className={label}>{t('domain.records.name')}</span>
                <span className={monoClass} translate="no">
                  {r.name}
                </span>
              </td>
              <td role="cell" className={cell}>
                <span className={label}>{t('domain.records.value')}</span>
                {r.value === null ? (
                  <span className="text-body-medium">{t('domain.records.providerIP')}</span>
                ) : (
                  <span className={monoClass} translate="no">
                    {r.value}
                  </span>
                )}
              </td>
              <td role="cell" className={cn(cell, 'medium:py-2')}>
                {r.value !== null && (
                  <Button
                    type="button"
                    variant="outline"
                    className={cn(wrapButtonClass, 'self-start')}
                    aria-label={t('domain.records.copyLabel', { type: r.type, name: r.name })}
                    onClick={() => void copy.copy(r.value!, t('domain.records.copied', { type: r.type, name: r.name }))}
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
      <CopyStatus copy={copy} />
      {domain.addrs.v6.length > 0 && <p className="text-body-medium text-on-surface-variant">{t('domain.records.ipv6')}</p>}
      <p className="text-body-medium text-on-surface-variant">{t('domain.records.delay')}</p>
      <HelpLink href={helpHref('domain', 'dns')}>{t('help.links.dns')}</HelpLink>
    </section>
  );
}

/** The time of day `ms` in the language, always 24 hours, e.g. "14:05". */
export function clock(ms: number, language: string) {
  return new Intl.DateTimeFormat(language, { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }).format(new Date(ms));
}

function CheckSection({ domain, check, onCheck }: { domain: Domain; check: Check; onCheck: () => void }) {
  const { t, i18n } = useTranslation();
  const locked = check.state === 'running' || check.state === 'wait';
  const wildcard = `*.${domain.host}`;

  function outcome(name: string, o: CheckOutcome, mode: DomainCheck['mode'], isWildcard: boolean) {
    if (o.reason === 'ok') return <Status kind="ok">{t('domain.check.ok', { name })}</Status>;
    const addrs = o.addrs.length > 0 && (
      <>
        {' '}
        {t('domain.check.addrs')}{' '}
        <span className={monoClass} translate="no">
          {o.addrs.join(', ')}
        </span>
      </>
    );
    // Without TLS a proxy of one's own may answer instead of this server: a note, not a problem.
    if (mode === 'dns' && o.reason === 'dns_other_host') {
      return (
        <Status kind="info">
          {t('domain.check.otherHostDNS', { name })}
          {addrs} {t('domain.check.proxy')}
        </Status>
      );
    }
    const text =
      isWildcard && o.reason === 'dns_missing'
        ? t('domain.check.wildcardMissing', { name })
        : `${t('domain.check.problem', { name })} ${t(reasonKey(o.reason))}`;
    return (
      <Status kind="problem">
        {text}
        {addrs}
      </Status>
    );
  }

  function waitText(w: Extract<Check, { state: 'wait' }>) {
    if (w.busy) return t('domain.check.busy');
    if (w.seconds < 60) return t('domain.check.wait', { count: w.seconds });
    return t('domain.check.waitLong', { count: Math.ceil(w.seconds / 60), time: clock(w.until, i18n.language) });
  }

  return (
    <section aria-labelledby="domain-check-title" className={sectionClass}>
      <h2 id="domain-check-title" className="text-title-large">
        {t('domain.check.title')}
      </h2>
      <p className="text-body-large">{t(domain.tls === 'off' ? 'domain.check.introDNS' : 'domain.check.intro')}</p>
      <div aria-live="polite" aria-atomic="true" className="flex flex-col gap-2">
        {check.state === 'running' && <p className="text-body-large">{t('domain.check.running')}</p>}
        {check.state === 'wait' && <Status kind={check.busy ? 'info' : 'problem'}>{waitText(check)}</Status>}
        {check.state === 'again' && <Status kind="info">{t('domain.check.again')}</Status>}
        {check.state === 'error' && <Status kind="problem">{t('domain.check.error')}</Status>}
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
        className={cn(wrapButtonClass, 'self-start', locked && 'cursor-not-allowed opacity-38')}
        aria-disabled={locked || undefined}
        onClick={() => {
          if (!locked) onCheck();
        }}
      >
        {t('domain.check.button')}
      </Button>
      <HelpLink href={helpHref('domain', 'warten')}>{t('help.links.wait')}</HelpLink>
    </section>
  );
}

function TLSSection({ domain }: { domain: Domain }) {
  const { t } = useTranslation();
  const copy = useCopy();
  if (domain.tls === 'off') {
    return (
      <section aria-labelledby="domain-tls-title" className={sectionClass}>
        <h2 id="domain-tls-title" className="text-title-large">
          {t('domain.tls.title')}
        </h2>
        <p className="flex gap-3 text-body-large">
          <ShieldOff aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
          <span>{t('domain.tls.off')}</span>
        </p>
        <ol className={stepsClass}>
          <li>{t('domain.tls.offSteps.records')}</li>
          <li>{t('domain.tls.offSteps.ports')}</li>
          <li>{t('domain.terminal.open')}</li>
          <li>
            <div className={stepClass}>
              <span>{t('domain.tls.offSteps.set')}</span>
              <CodeBlock code={setPublicURLCommand(domain.host)} copy={copy} />
              <CodeBlock code={SET_TLS_COMMAND} copy={copy} />
              <span className="text-body-medium text-on-surface-variant">{t('domain.terminal.sudo')}</span>
              <span className="text-body-medium text-on-surface-variant">{t('domain.tls.offSteps.addr')}</span>
              <CodeBlock code={UNSET_ADDR_COMMAND} copy={copy} />
            </div>
          </li>
          <li>
            <div className={stepClass}>
              <span>{t('domain.tls.offSteps.restart')}</span>
              <CodeBlock code={RESTART_COMMAND} copy={copy} />
              <span className="text-body-medium text-on-surface-variant">{t('domain.tls.offSteps.ports80')}</span>
            </div>
          </li>
        </ol>
        <CopyStatus copy={copy} />
        <HelpLink href={helpHref('domain', 'zertifikat')}>{t('help.links.certificate')}</HelpLink>
      </section>
    );
  }
  const core = domain.hosts.find((h) => h.host === domain.host);
  const active = core?.state === 'valid';
  const paused = core?.state === 'paused';
  return (
    <section aria-labelledby="domain-tls-title" className={sectionClass}>
      <h2 id="domain-tls-title" className="text-title-large">
        {t('domain.tls.title')}
      </h2>
      <p className="flex gap-3 text-body-large">
        {active ? (
          <ShieldCheck aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-primary" />
        ) : paused ? (
          <TriangleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-error" />
        ) : (
          <Clock aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
        )}
        <span>{t(active ? 'domain.tls.active' : paused ? 'domain.tls.pausedHead' : 'domain.tls.waiting', { host: domain.host })}</span>
      </p>
      {paused && (
        <>
          <CodeBlock code={retryCommand(domain.host)} copy={copy} />
          <CopyStatus copy={copy} />
        </>
      )}
      {domain.hosts.length === 0 ? (
        <p className="text-body-medium text-on-surface-variant">{t('domain.tls.none')}</p>
      ) : (
        <ul className="flex flex-col gap-3">
          {domain.hosts.map((h) => (
            <HostItem key={h.host} host={h} />
          ))}
        </ul>
      )}
      {domain.hosts.some((h) => h.state === 'paused') && (
        <HelpLink href={helpHref('domain', 'pausiert')}>{t('help.links.paused')}</HelpLink>
      )}
      <HelpLink href={helpHref('domain', 'zertifikat')}>{t('help.links.certificate')}</HelpLink>
    </section>
  );
}

function HostItem({ host: h }: { host: HostStatus }) {
  const { t, i18n } = useTranslation();
  const valid = h.state === 'valid';
  const lines: string[] = [];
  if (h.reason && h.reason !== 'ok') lines.push(t(reasonKey(h.reason)));
  if (h.state === 'paused') lines.push(t('domain.tls.paused', { command: retryCommand(h.host) }));
  if (h.state === 'pending' && !h.reason) lines.push(t('domain.tls.firstAttempt'));
  return (
    <li className="flex flex-col gap-1 rounded-medium bg-surface-container-low p-3">
      <span className={cn(monoClass, 'text-title-small')} translate="no">
        {h.host}
      </span>
      <Status kind={valid ? 'ok' : 'problem'}>{t(stateKey(h.state))}</Status>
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
