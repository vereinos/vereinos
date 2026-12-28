import { useCallback, useEffect, useId, useRef, useState } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { RotateCw, SquareTerminal } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { useDesktopOnly } from '@/components/desktop-only';
import { Forbidden } from '@/components/forbidden';
import { HelpLink } from '@/components/help-link';
import { Hint } from '@/components/hint';
import { PageHeading } from '@/components/page-heading';
import { ReauthCancelled, useReauth } from '@/components/reauth-dialog';
import { skipLinkClass } from '@/components/skip-link';
import { TerminalConfirmDialog, type ConfirmOutcome } from '@/components/terminal-confirm-dialog';
import { wrapButtonClass } from '@/components/wrap-button';
import { ADMIN_PATH } from '@/lib/admin';
import { ApiError, needsReauth } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import {
  checkTerminal,
  isEndReason,
  parseConfirm,
  parseConfirmClosed,
  parseEnd,
  resizeMessage,
  terminalSocketURL,
  type ConfirmRequest,
  type EndReason,
} from '@/lib/terminal';
import { helpHref } from '@/lib/help';
import { useApiError } from '@/lib/use-api-error';
import type { LeaveDirection } from '@/terminal/keys';
import type { Size } from '@/terminal/size';
import { TerminalView, type TerminalHandle } from '@/terminal/terminal-view';

/**
 * intro → checking → (reauth) → connecting → connected → ended(reason);
 * after the check also unavailable (no supervisor), already_open (409) or
 * error.
 */
export type Phase =
  | 'intro'
  | 'checking'
  | 'reauth'
  | 'connecting'
  | 'connected'
  | 'ended'
  | 'unavailable'
  | 'already_open'
  | 'error'
  | 'forbidden';

interface View {
  phase: Phase;
  reason?: EndReason;
  /** The terminal is shown from connecting on and stays after the end. */
  attempt: number | null;
}

/** "exit" and "closed" read the same. */
function endKey(reason: EndReason): string {
  return reason === 'exit' ? 'closed' : reason;
}

const RECONNECT_PHASES: Phase[] = ['ended', 'already_open', 'error'];

/**
 * The web terminal (/verwaltung/terminal). An intro card with the warning
 * for laypeople, then the check of the core; only when a start is possible
 * it asks for a fresh confirmation, then opens the WebSocket. Input and
 * output stay in this tab: nothing is stored, logged or sent elsewhere.
 */
export function AdminTerminalPage() {
  const { t } = useTranslation();
  const { auth, refresh } = useAuth();
  const onError = useApiError();
  const totp = auth.state === 'ready' && auth.status.account?.factors?.totp === true;
  const { withReauth, dialog } = useReauth(totp, t('admin.terminal.reauth'));
  const [view, setView] = useState<View>({ phase: 'intro', attempt: null });
  const [screenReader, setScreenReader] = useState(false);
  // The action the shell asked for, until it is answered or closed.
  const [confirm, setConfirm] = useState<ConfirmRequest | null>(null);
  // Set when the dialog closes, shown one render later: by then the dialog
  // has closed and the page is no longer inert, so the status is read out.
  const [outcome, setOutcome] = useState<{ value: ConfirmOutcome; shown: boolean } | null>(null);
  const confirmID = useRef<string | null>(null);

  const alive = useRef(true);
  const socket = useRef<WebSocket | null>(null);
  const terminal = useRef<TerminalHandle | null>(null);
  const size = useRef<Size | null>(null);
  // Output that arrived before the terminal was mounted.
  const pending = useRef<Uint8Array[]>([]);
  const srToggle = useRef<HTMLInputElement>(null);
  const stopButton = useRef<HTMLButtonElement>(null);
  const afterTerminal = useRef<HTMLDivElement>(null);
  const attempts = useRef(0);
  const keysHint = useId();
  // On a phone no session opens; a running one is not cut off.
  const desktop = useDesktopOnly('terminal');

  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
      socket.current?.close(1000);
      socket.current = null;
    };
  }, []);

  const setPhase = useCallback((phase: Phase, reason?: EndReason) => {
    if (alive.current) setView((v) => ({ ...v, phase, reason }));
  }, []);

  // Runs after the effect of the dialog that closed it (children first).
  useEffect(() => {
    if (outcome && !outcome.shown) setOutcome({ ...outcome, shown: true });
  }, [outcome]);

  // Into the terminal once it runs; it may mount after the socket opened.
  useEffect(() => {
    if (view.phase === 'connected') terminal.current?.focus();
  }, [view.phase]);

  function connect(recheck: () => void) {
    const ws = new WebSocket(terminalSocketURL());
    ws.binaryType = 'arraybuffer';
    socket.current = ws;
    let opened = false;
    let end: string | null = null;
    ws.onopen = () => {
      opened = true;
      if (size.current) ws.send(resizeMessage(size.current.rows, size.current.cols));
      setPhase('connected');
    };
    ws.onmessage = (ev: MessageEvent) => {
      if (typeof ev.data === 'string') {
        // Unknown or broken messages are ignored; they never end the terminal.
        const asked = parseConfirm(ev.data);
        const closed = asked ? null : parseConfirmClosed(ev.data);
        if (asked) {
          confirmID.current = asked.id;
          if (alive.current) {
            setOutcome(null);
            setConfirm(asked);
          }
        } else if (closed) {
          if (closed.id === confirmID.current && alive.current) {
            confirmID.current = null;
            setOutcome({ value: closed.state, shown: false });
            setConfirm(null);
          }
        } else {
          end = parseEnd(ev.data) ?? end;
        }
        return;
      }
      const chunk = new Uint8Array(ev.data as ArrayBuffer);
      if (terminal.current) terminal.current.write(chunk);
      else pending.current.push(chunk);
    };
    ws.onclose = () => {
      const byUser = socket.current !== ws;
      if (!byUser) socket.current = null;
      if (!alive.current) return;
      // A request of an ended terminal is cancelled.
      confirmID.current = null;
      setConfirm(null);
      if (byUser) {
        setPhase('ended', 'closed');
      } else if (end !== null) {
        if (isEndReason(end)) setPhase('ended', end);
        else setPhase('error');
        if (end === 'session_ended') void refresh();
      } else if (!opened) {
        // The check said yes, yet the upgrade failed (someone was faster):
        // the check once more tells why.
        recheck();
      } else {
        setPhase('error');
      }
    };
  }

  async function start(again = false) {
    if (socket.current || desktop.blocked) return;
    setView({ phase: 'checking', attempt: null });
    pending.current = [];
    try {
      await withReauth(async () => {
        setPhase('checking');
        try {
          await checkTerminal();
        } catch (e) {
          if (needsReauth(e)) setPhase('reauth');
          throw e;
        }
      });
    } catch (e) {
      if (!alive.current) return;
      if (e instanceof ReauthCancelled) setPhase('intro');
      else if (e instanceof ApiError && e.status === 503 && e.code === 'supervisor_off') setPhase('unavailable');
      else if (e instanceof ApiError && e.status === 409 && e.code === 'terminal_open') setPhase('already_open');
      else {
        const problem = onError(e);
        if (problem === 'forbidden') setPhase('forbidden');
        else if (problem !== 'unauthenticated') setPhase('error');
      }
      return;
    }
    if (!alive.current) return;
    if (again) {
      // The check found nothing in the way, but the start failed.
      setPhase('error');
      return;
    }
    attempts.current += 1;
    setView({ phase: 'connecting', attempt: attempts.current });
    connect(() => void start(true));
  }

  function stop() {
    const ws = socket.current;
    if (!ws) return;
    socket.current = null;
    ws.close(1000);
  }

  function leave(direction: LeaveDirection) {
    (direction === 'forward' ? stopButton.current : srToggle.current)?.focus();
  }

  const { phase, reason, attempt } = view;
  if (phase === 'forbidden') return <Forbidden />;
  const live = phase === 'connecting' || phase === 'connected';

  return (
    <div className="flex min-w-0 flex-col gap-4" data-terminal-page={phase}>
      <PageHeading>{t('admin.terminal.title')}</PageHeading>
      <HelpLink href={helpHref('terminal')}>{t('admin.terminal.help')}</HelpLink>
      {/* The notice already says why a phone is a poor fit; never both. */}
      {desktop.blocked && !live ? (
        desktop.notice
      ) : (
        <p className="text-body-medium text-on-surface-variant medium:hidden" data-terminal-mobile="">
          {t('admin.terminal.mobile')}
        </p>
      )}

      {phase === 'intro' && (
        <section className="flex flex-col gap-4 rounded-medium border border-outline-variant bg-surface-container-low p-4">
          <p className="text-body-large">{t('admin.terminal.warning')}</p>
          <ul className="list-disc ps-6 text-body-medium text-on-surface-variant">
            <li>{t('admin.terminal.limitDuration')}</li>
            <li>{t('admin.terminal.limitIdle')}</li>
            <li>{t('admin.terminal.limitOne')}</li>
          </ul>
          <div className="flex flex-wrap gap-2">
            {!desktop.blocked && (
              <Button className={wrapButtonClass} onClick={() => void start()}>
                <SquareTerminal aria-hidden="true" />
                {t('admin.terminal.open')}
              </Button>
            )}
            <Button asChild variant="ghost" className={wrapButtonClass}>
              <Link to={ADMIN_PATH}>{t('admin.terminal.notNow')}</Link>
            </Button>
          </div>
        </section>
      )}

      <div role="status" className="text-body-large empty:hidden" data-terminal-status="">
        {(phase === 'checking' || phase === 'reauth') && t('admin.terminal.checking')}
        {phase === 'connecting' && t('admin.terminal.connecting')}
        {phase === 'ended' && reason && t(`admin.terminal.end.${endKey(reason)}`)}
        {phase === 'unavailable' && t('admin.terminal.unavailable')}
        {phase === 'already_open' && t('admin.terminal.alreadyOpen')}
        {phase === 'error' && t('admin.terminal.error')}
      </div>

      {(RECONNECT_PHASES.includes(phase) || phase === 'unavailable') && (
        <div className="flex flex-wrap gap-2">
          {RECONNECT_PHASES.includes(phase) && !desktop.blocked && (
            <Button className={wrapButtonClass} onClick={() => void start()}>
              <RotateCw aria-hidden="true" />
              {t('admin.terminal.reconnect')}
            </Button>
          )}
          <Button asChild variant="ghost" className={wrapButtonClass}>
            <Link to={ADMIN_PATH}>{t('admin.terminal.toAdmin')}</Link>
          </Button>
        </div>
      )}

      {attempt !== null && (
        <section className="flex min-w-0 flex-col gap-3" aria-label={t('admin.terminal.sessionLabel')}>
          <p className="text-body-medium text-on-surface-variant" id={keysHint}>
            {t('admin.terminal.keys')}
          </p>
          <label className="flex min-h-12 cursor-pointer items-center gap-3 self-start text-body-large">
            <input
              ref={srToggle}
              type="checkbox"
              checked={screenReader}
              onChange={(e) => setScreenReader(e.target.checked)}
              className="size-5 shrink-0 accent-primary"
            />
            {t('admin.terminal.screenReader')}
          </label>
          {/* Past the terminal without going through it; no hash, so the router stays put. */}
          <a
            href="#"
            className={cn(skipLinkClass, 'self-start')}
            onClick={(e) => {
              e.preventDefault();
              (stopButton.current ?? afterTerminal.current)?.focus();
            }}
            data-terminal-skip=""
          >
            {t('admin.terminal.skip')}
          </a>
          <TerminalView
            key={attempt}
            ref={(h) => {
              terminal.current = h;
              if (h && pending.current.length > 0) {
                for (const chunk of pending.current.splice(0)) h.write(chunk);
              }
            }}
            label={t('admin.terminal.label')}
            describedBy={keysHint}
            inputLabel={t('admin.terminal.inputLabel')}
            tooMuchOutput={t('admin.terminal.tooMuchOutput')}
            linkQuestion={(url) => t('admin.terminal.openLink', { url })}
            screenReader={screenReader}
            disabled={!live}
            onInput={(data) => {
              const ws = socket.current;
              if (ws && ws.readyState === WebSocket.OPEN) ws.send(new TextEncoder().encode(data));
            }}
            onResize={(s) => {
              size.current = s;
              const ws = socket.current;
              if (ws && ws.readyState === WebSocket.OPEN) ws.send(resizeMessage(s.rows, s.cols));
            }}
            onLeave={leave}
          />
          <div
            ref={afterTerminal}
            tabIndex={-1}
            className="sr-only self-start rounded-sm text-body-medium text-on-surface-variant focus:not-sr-only focus:outline-3 focus:outline-solid focus:outline-offset-2 focus:outline-ring"
            data-terminal-after=""
          >
            {t('admin.terminal.endMark')}
          </div>
          {live && (
            <Hint name="terminal.stop">
              <Button ref={stopButton} variant="outline" className={`${wrapButtonClass} self-start`} onClick={stop}>
                {t('admin.terminal.stop')}
              </Button>
            </Hint>
          )}
        </section>
      )}
      {/* Speaks only once the dialog closed; while it is open, the dialog does. */}
      <div role="status" aria-atomic="true" className="text-body-large empty:hidden" data-terminal-confirm-outcome="">
        {outcome?.shown && t(`admin.terminal.confirm.outcome.${outcome.value}`)}
      </div>
      <TerminalConfirmDialog
        request={confirm}
        totp={totp}
        onClosed={(o) => {
          confirmID.current = null;
          setOutcome({ value: o, shown: false });
          setConfirm(null);
        }}
        returnFocus={() => terminal.current?.focus()}
      />
      {dialog}
    </div>
  );
}
