import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Bot, Unlink } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { errorKind } from '@/lib/auth';
import { grantsHave, useGrants } from '@/lib/grants-context';
import { helpHref } from '@/lib/help';
import { disconnect, listConnections, RIGHT_MCP_USE, type Connection } from '@/lib/mcp';
import { Dialog } from './dialog';
import { HelpLink } from './help-link';
import { Hint } from './hint';

type Load = { state: 'loading' } | { state: 'error' } | { state: 'ready'; connections: Connection[] };

/**
 * "Connected AI applications" on the security page: the connections of the
 * own account with "Disconnect". It shows for accounts with core.mcp.use
 * and for every account that still has a connection.
 */
export function McpConnections({ className }: { className: string }) {
  const { t, i18n } = useTranslation();
  const grants = useGrants();
  const [load, setLoad] = useState<Load>({ state: 'loading' });
  const [confirm, setConfirm] = useState<Connection | null>(null);
  const [busy, setBusy] = useState(false);
  const [status, setStatus] = useState('');
  const [error, setError] = useState('');

  const reload = useCallback(async () => {
    try {
      setLoad({ state: 'ready', connections: await listConnections() });
    } catch {
      setLoad({ state: 'error' });
    }
  }, []);

  useEffect(() => {
    void reload();
  }, [reload]);

  const allowed = grantsHave(grants, RIGHT_MCP_USE);
  const connections = load.state === 'ready' ? load.connections : [];
  if (!allowed && connections.length === 0) return null;

  const date = (d: Date) => new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium' }).format(d);
  const name = (c: Connection) => c.clientName || c.clientHost;

  async function end(c: Connection) {
    setConfirm(null);
    if (busy) return;
    setBusy(true);
    setError('');
    setStatus('');
    try {
      await disconnect(c.id);
      setStatus(t('mcp.connections.disconnected', { name: name(c) }));
    } catch (err) {
      setError(t(`auth.error.${errorKind(err)}`));
    } finally {
      setBusy(false);
      await reload();
    }
  }

  return (
    <section aria-labelledby="mcp-title" className={className}>
      <div className="flex items-center gap-3">
        <Bot aria-hidden="true" className="size-6 text-primary" />
        <h2 id="mcp-title" className="text-title-large">
          {t('mcp.connections.title')}
        </h2>
      </div>
      <p className="text-body-medium text-on-surface-variant">{t('mcp.connections.intro')}</p>
      <div aria-live="polite" aria-atomic="true" className="text-body-medium empty:hidden">
        {status}
      </div>
      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
        {error}
      </div>
      {load.state === 'loading' && (
        <p role="status" className="text-body-medium">
          {t('mcp.connections.loading')}
        </p>
      )}
      {load.state === 'error' && (
        <div className="flex flex-col items-start gap-2">
          <p role="alert" className="text-body-medium text-error">
            {t('mcp.connections.loadError')}
          </p>
          <Button variant="outline" onClick={() => void reload()}>
            {t('auth.gate.retry')}
          </Button>
        </div>
      )}
      {load.state === 'ready' && connections.length === 0 && (
        <>
          <p className="text-body-large">{t('mcp.connections.none')}</p>
          <HelpLink href={helpHref('ki-anwendungen')}>{t('mcp.connections.help')}</HelpLink>
        </>
      )}
      {connections.length > 0 && (
        <ul className="flex flex-col divide-y divide-outline-variant">
          {connections.map((c) => (
            <li key={c.id} className="flex flex-col gap-2 py-3 medium:flex-row medium:items-center medium:justify-between">
              <div className="flex min-w-0 flex-col gap-1">
                <p className="text-title-medium break-words">{name(c)}</p>
                <p className="text-body-small break-all text-on-surface-variant">{c.clientHost}</p>
                <p className="text-body-small text-on-surface-variant">
                  {t('mcp.connections.since', { date: date(c.createdAt) })}
                  {' · '}
                  {c.lastUsedAt ? t('mcp.connections.lastUsed', { date: date(c.lastUsedAt) }) : t('mcp.connections.neverUsed')}
                </p>
              </div>
              <Hint name="security.disconnectAi">
                <Button
                  variant="ghost"
                  className="shrink-0 self-start medium:self-auto"
                  aria-label={t('mcp.connections.disconnectLabel', { name: name(c) })}
                  aria-disabled={busy || undefined}
                  onClick={() => setConfirm(c)}
                >
                  <Unlink aria-hidden="true" />
                  {t('mcp.connections.disconnect')}
                </Button>
              </Hint>
            </li>
          ))}
        </ul>
      )}
      <Dialog open={confirm !== null} title={t('mcp.connections.disconnectTitle')} onClose={() => setConfirm(null)}>
        <p className="text-body-medium">
          {confirm ? t('mcp.connections.disconnectText', { name: name(confirm), host: confirm.clientHost }) : ''}
        </p>
        <div className="flex flex-wrap justify-end gap-2">
          <Button variant="ghost" onClick={() => setConfirm(null)}>
            {t('auth.cancel')}
          </Button>
          <Button variant="destructive" onClick={() => confirm && void end(confirm)}>
            {t('mcp.connections.disconnect')}
          </Button>
        </div>
      </Dialog>
    </section>
  );
}
