import { useEffect, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import { matchPath, Navigate, useLocation, useNavigate } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { ConversationList } from './components/conversation-list';
import { ConversationView } from './components/conversation-view';
import { AddMembers } from './components/add-members';
import { GroupInfo } from './components/group-info';
import { NewConversation } from './components/new-conversation';
import { NewGroup } from './components/new-group';
import { NewRoleGroup } from './components/new-role-group';
import { SearchPanel } from './components/search';
import { SessionPage } from './components/session-page';
import { TopBar } from './components/top-bar';
import { useChat } from './lib/context';
import { EXPANDED, useMedia } from './lib/media';

type Detail =
  | { kind: 'none' }
  | { kind: 'conversation'; id: number }
  | { kind: 'info'; id: number }
  | { kind: 'addMembers'; id: number }
  | { kind: 'new' }
  | { kind: 'newGroup' }
  | { kind: 'newRole' }
  | { kind: 'search' };

function detailOf(pathname: string): Detail | null {
  if (pathname === '/') return { kind: 'none' };
  if (pathname === '/neu') return { kind: 'new' };
  if (pathname === '/neu/gruppe') return { kind: 'newGroup' };
  if (pathname === '/neu/rolle') return { kind: 'newRole' };
  if (pathname === '/suche') return { kind: 'search' };
  for (const [pattern, kind] of [
    ['/c/:id', 'conversation'],
    ['/c/:id/info', 'info'],
    ['/c/:id/info/neu', 'addMembers'],
  ] as const) {
    const m = matchPath(pattern, pathname);
    const id = Number(m?.params.id);
    if (m && Number.isSafeInteger(id) && id > 0) return { kind, id };
  }
  return null;
}

/** Whether a key press goes into a field rather than to the page. */
function typing(target: EventTarget | null): boolean {
  return (
    target instanceof HTMLElement &&
    (target.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName))
  );
}

/**
 * Routes: / list, /c/:id history (?m= jumps to a message), /c/:id/info
 * group info, /c/:id/info/neu add members, /neu choose a person,
 * /neu/gruppe create a group, /neu/rolle create the group of a role,
 * /suche search (?q=). From 840 px on (M3 "expanded") list and
 * detail side by side, below that one of them; the search takes the place
 * of the list. "/" outside fields and Ctrl/Cmd+K open the search.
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

  const ready = state.phase === 'ready';
  useEffect(() => {
    if (!ready) return;
    const onKey = (e: KeyboardEvent) => {
      const slash = e.key === '/' && !e.ctrlKey && !e.metaKey && !e.altKey && !typing(e.target);
      const k = e.key.toLowerCase() === 'k' && (e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey;
      if (!slash && !k) return;
      e.preventDefault();
      // On /suche already: the same address again moves the focus back into the field.
      const open = location.pathname === '/suche';
      navigateRef.current(open ? `/suche${location.search}` : '/suche', { replace: open });
    };
    document.addEventListener('keydown', onKey);
    return () => document.removeEventListener('keydown', onKey);
  }, [ready, location.pathname, location.search]);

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
      const search = detail.kind === 'search';
      const showList = expanded || detail.kind === 'none' || search;
      const showDetail = expanded || (detail.kind !== 'none' && !search);
      body = (
        <div className="flex min-h-0 flex-1">
          {showList && (
            <aside
              className={cn('flex min-h-0 flex-col', expanded ? 'border-outline-variant w-90 shrink-0 border-e' : 'min-w-0 flex-1')}
              data-pane="list"
            >
              {search ? (
                <SearchPanel />
              ) : (
                <ConversationList selected={'id' in detail ? detail.id : null} />
              )}
            </aside>
          )}
          {showDetail && (
            <main className="flex min-h-0 min-w-0 flex-1 flex-col" data-pane="detail">
              {detail.kind === 'conversation' && <ConversationView id={detail.id} compact={!expanded} />}
              {detail.kind === 'info' && <GroupInfo key={detail.id} id={detail.id} />}
              {detail.kind === 'addMembers' && <AddMembers key={detail.id} id={detail.id} />}
              {detail.kind === 'new' && <NewConversation compact={!expanded} />}
              {detail.kind === 'newGroup' && <NewGroup compact={!expanded} />}
              {detail.kind === 'newRole' && <NewRoleGroup compact={!expanded} />}
              {(detail.kind === 'none' || search) && (
                <p className="text-body-large text-on-surface-variant m-auto p-4">
                  {t(search ? 'search.choose' : 'list.choose')}
                </p>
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
