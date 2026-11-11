import { useCallback, useEffect, useState } from 'react';
import { Link, useSearchParams } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Globe, ShieldAlert } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { AuthLayout } from '@/components/auth-layout';
import { ReauthCancelled, useReauth } from '@/components/reauth-dialog';
import { wrapButtonClass } from '@/components/wrap-button';
import { ApiError, errorKind } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import { approveRequest, denyRequest, getRequest, localText, REQUEST_PARAM, type ConnectRequest, type ModuleTexts } from '@/lib/mcp';
import { goTo } from '@/lib/reload';

type Load = { state: 'loading' } | { state: 'missing' } | { state: 'error' } | { state: 'ready'; request: ConnectRequest };

/**
 * The consent page of the MCP gateway (/verbinden?anfrage=<id>): an AI
 * application asks to read with the rights of the account. A decision
 * page, no wizard: allow or refuse, then back to the application.
 */
export function ConnectPage() {
  const { t } = useTranslation();
  const { auth } = useAuth();
  const [params] = useSearchParams();
  const id = params.get(REQUEST_PARAM) ?? '';
  const [load, setLoad] = useState<Load>({ state: 'loading' });
  const [busy, setBusy] = useState(false);
  const [leaving, setLeaving] = useState(false);
  const [error, setError] = useState('');
  const totp = auth.state === 'ready' && auth.status.account?.factors?.totp === true;
  const host = load.state === 'ready' ? load.request.client.host : '';
  const { withReauth, dialog } = useReauth(totp, host ? t('mcp.connect.reauthDetail', { host }) : undefined);

  const reload = useCallback(async () => {
    if (!id) {
      setLoad({ state: 'missing' });
      return;
    }
    setLoad({ state: 'loading' });
    try {
      setLoad({ state: 'ready', request: await getRequest(id) });
    } catch (err) {
      setLoad({ state: err instanceof ApiError && err.status === 404 ? 'missing' : 'error' });
    }
  }, [id]);

  useEffect(() => {
    void reload();
  }, [reload]);

  async function decide(action: () => Promise<string>) {
    if (busy || leaving) return;
    setBusy(true);
    setError('');
    try {
      const to = await withReauth(action);
      setLeaving(true);
      goTo(to);
    } catch (err) {
      if (err instanceof ApiError && err.status === 404) setLoad({ state: 'missing' });
      else if (!(err instanceof ReauthCancelled)) setError(t(`auth.error.${errorKind(err)}`));
    } finally {
      setBusy(false);
    }
  }

  return (
    <AuthLayout title={t('mcp.connect.title')}>
      {load.state === 'loading' && (
        <p role="status" className="text-body-large">
          {t('mcp.connect.loading')}
        </p>
      )}
      {load.state === 'missing' && (
        <>
          <p role="alert" className="text-body-large">
            {t('mcp.connect.missing')}
          </p>
          <Button asChild variant="outline" className={`self-start ${wrapButtonClass}`}>
            <Link to="/">{t('mcp.connect.toDesk')}</Link>
          </Button>
        </>
      )}
      {load.state === 'error' && (
        <div className="flex flex-col items-start gap-2">
          <p role="alert" className="text-body-large text-error">
            {t('mcp.connect.loadError')}
          </p>
          <Button variant="outline" onClick={() => void reload()}>
            {t('auth.gate.retry')}
          </Button>
        </div>
      )}
      {load.state === 'ready' && (
        <Decision
          request={load.request}
          busy={busy || leaving}
          leaving={leaving}
          error={error}
          onAllow={() => void decide(() => approveRequest(id))}
          onDeny={() => void decide(() => denyRequest(id))}
        />
      )}
      {dialog}
    </AuthLayout>
  );
}

function Decision({
  request,
  busy,
  leaving,
  error,
  onAllow,
  onDeny,
}: {
  request: ConnectRequest;
  busy: boolean;
  leaving: boolean;
  error: string;
  onAllow: () => void;
  onDeny: () => void;
}) {
  const { t, i18n } = useTranslation();
  const { client } = request;
  // Without a name in the manifest the ID would be all there is; it says
  // nothing to a member.
  const moduleHeading = (names: ModuleTexts) => {
    const name = localText(names, i18n.language, '');
    return name ? t('mcp.connect.moduleGroup', { name }) : t('mcp.connect.moduleGroupUnnamed');
  };
  return (
    <>
      <p className="text-body-large">
        {client.name ? t('mcp.connect.wants', { name: client.name }) : t('mcp.connect.wantsUnnamed')}
      </p>
      <div className="flex flex-col gap-1 rounded-large bg-surface-container p-4">
        <p className="text-label-large text-on-surface-variant">{t('mcp.connect.host')}</p>
        <p className="flex items-center gap-2 text-title-large break-all" data-client-host="">
          <Globe aria-hidden="true" className="size-5 shrink-0 text-primary" />
          {client.host}
        </p>
        <p className="text-body-small text-on-surface-variant">{t('mcp.connect.hostHint')}</p>
      </div>
      <section aria-labelledby="connect-tools" className="flex flex-col gap-2">
        <h2 id="connect-tools" className="text-title-medium">
          {t('mcp.connect.toolsTitle')}
        </h2>
        <ul className="flex list-disc flex-col gap-1 pl-6 text-body-medium">
          {request.tools.map((name) => (
            <li key={name}>
              {t(`mcp.tools.${name}`)}
              {request.personalTools.includes(name) && (
                <span className="block text-body-small text-on-surface-variant" data-personal="">
                  {t('mcp.connect.personal')}
                </span>
              )}
            </li>
          ))}
        </ul>
        {request.moduleTools.map((group) => (
          <section key={group.module} aria-labelledby={`connect-module-${group.module}`} className="flex flex-col gap-1" data-module-tools={group.module}>
            <h3 id={`connect-module-${group.module}`} className="text-title-small">
              {moduleHeading(group.moduleName)}
            </h3>
            <ul className="flex list-disc flex-col gap-1 pl-6 text-body-medium">
              {group.tools.map((tool) => (
                <li key={tool.name}>
                  {localText(tool.title, i18n.language, tool.name)}
                  {tool.personal && (
                    <span className="block text-body-small text-on-surface-variant" data-personal="">
                      {t('mcp.connect.personal')}
                    </span>
                  )}
                </li>
              ))}
            </ul>
          </section>
        ))}
        <p className="text-body-small text-on-surface-variant">{t('mcp.connect.readOnly')}</p>
        <p className="text-body-small text-on-surface-variant">{t('mcp.connect.moreLater')}</p>
      </section>
      <p role="note" className="flex gap-2 rounded-large bg-tertiary-container p-4 text-body-medium text-on-tertiary-container">
        <ShieldAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
        <span>{t('mcp.connect.thirdCountry')}</span>
      </p>
      <p className="text-body-small break-all text-on-surface-variant">{t('mcp.connect.redirect', { uri: request.redirectUri })}</p>
      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
        {error}
      </div>
      <div aria-live="polite" aria-atomic="true" className="text-body-medium empty:hidden">
        {leaving ? t('mcp.connect.leaving') : ''}
      </div>
      {request.allowed ? (
        <div className="flex flex-wrap gap-2">
          <Button className={wrapButtonClass} aria-disabled={busy || undefined} onClick={onAllow}>
            {t('mcp.connect.allow')}
          </Button>
          <Button variant="outline" className={wrapButtonClass} aria-disabled={busy || undefined} onClick={onDeny}>
            {t('mcp.connect.deny')}
          </Button>
        </div>
      ) : (
        <div className="flex flex-col items-start gap-3" data-not-allowed="">
          <p className="text-title-medium">{t('mcp.connect.notAllowedTitle')}</p>
          <p className="text-body-medium text-on-surface-variant">{t('mcp.connect.notAllowed')}</p>
          <Button asChild variant="outline" className={wrapButtonClass}>
            <Link to="/">{t('mcp.connect.toDesk')}</Link>
          </Button>
        </div>
      )}
    </>
  );
}
