import { useEffect, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import { matchPath, Navigate, useLocation, useNavigate } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { ConversationList } from './components/conversation-list';
import { ConversationView } from './components/conversation-view';
import { NewConversation } from './components/new-conversation';
import { SessionPage } from './components/session-page';
import { TopBar } from './components/top-bar';
import { useChat } from './lib/context';
import { EXPANDED, useMedia } from './lib/media';

type Detail = { kind: 'none' } | { kind: 'conversation'; id: number } | { kind: 'new' };

function detailOf(pathname: string): Detail | null {
  if (pathname === '/') return { kind: 'none' };
  if (pathname === '/neu') return { kind: 'new' };
  const m = matchPath('/c/:id', pathname);
  const id = Number(m?.params.id);
  if (m && Number.isSafeInteger(id) && id > 0) return { kind: 'conversation', id };
  return null;
}

/**
 * Routes: / list, /c/:id history, /neu choose a person. From 840 px on
 * (M3 "expanded") list and detail side by side, below that one of them.
 */
export function App() {
  const { t } = useTranslation();
  const [state, store] = useChat();
  const location = useLocation();
  const navigate = useNavigate();
  const expanded = useMedia(EXPANDED);

  // useNavigate changes with the location; the start must run once.
  const navigateRef = useRef(navigate);
  navigateRef.current = navigate;
  useEffect(() => {
    let live = true;
    void store.start().then((route) => {
      if (live && route) navigateRef.current(route, { replace: true });
    });
    return () => {
      live = false;
    };
  }, [store]);

  useEffect(() => {
    store.setRoute(location.pathname);
  }, [store, location.pathname]);

  const detail = detailOf(location.pathname);
  if (!detail) return <Navigate to="/" replace />;

  let body;
  switch (state.phase) {
    case 'loading':
      body = (
        <p role="status" className="text-body-large text-on-surface-variant p-4">
          {t('app.loading')}
        </p>
      );
      break;
    case 'failed':
      body = (
        <div className="flex flex-col items-start gap-4 p-4">
          <p role="alert" className="text-body-large">
            {t('app.failed')}
          </p>
          <Button onClick={() => store.retry()}>{t('app.retry')}</Button>
        </div>
      );
      break;
    case 'expired':
    case 'signed-out':
      body = <SessionPage kind={state.phase} />;
      break;
    case 'ready': {
      const showList = expanded || detail.kind === 'none';
      const showDetail = expanded || detail.kind !== 'none';
      body = (
        <div className="flex min-h-0 flex-1">
          {showList && (
            <aside
              className={cn('flex min-h-0 flex-col', expanded ? 'border-outline-variant w-90 shrink-0 border-e' : 'flex-1')}
              data-pane="list"
            >
              <ConversationList selected={detail.kind === 'conversation' ? detail.id : null} />
            </aside>
          )}
          {showDetail && (
            <main className="flex min-h-0 min-w-0 flex-1 flex-col" data-pane="detail">
              {detail.kind === 'conversation' && <ConversationView id={detail.id} compact={!expanded} />}
              {detail.kind === 'new' && <NewConversation compact={!expanded} />}
              {detail.kind === 'none' && (
                <p className="text-body-large text-on-surface-variant m-auto p-4">{t('list.choose')}</p>
              )}
            </main>
          )}
        </div>
      );
      break;
    }
  }

  return (
    <div className="bg-background text-on-surface flex h-dvh flex-col">
      <TopBar coreURL={state.me?.core_url ?? null} />
      {body}
    </div>
  );
}
