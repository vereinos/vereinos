import { BadgeCheck, BellOff, Search, SquarePen, Users } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import type { Conversation } from '@/lib/api';
import { useChat } from '@/lib/context';
import { listTime } from '@/lib/format';
import { ListMenu } from './menu';
import { NamesBanner } from './names-banner';
import { useNameText } from './names';

/** Name of a conversation: the group's, or the other person's. */
export function useTitle(): (c: Conversation) => string {
  const [, store] = useChat();
  const name = useNameText();
  return (c) => (c.kind === 'group' ? c.name : name(store.partnerOf(c)));
}

export function ConversationList({ selected }: { selected: number | null }) {
  const { t, i18n } = useTranslation();
  const [state, store] = useChat();
  const navigate = useNavigate();
  const title = useTitle();
  const { conversations, conversationsLoaded } = state;

  return (
    <section aria-labelledby="list-title" className="flex min-h-0 flex-1 flex-col">
      <header className="flex items-center gap-1 px-4 py-2">
        <h1 id="list-title" className="text-title-large me-auto">
          {t('list.title')}
        </h1>
        <Button variant="ghost" size="icon" aria-label={t('search.open')} onClick={() => navigate('/suche')}>
          <Search aria-hidden="true" />
        </Button>
        <Button variant="ghost" size="icon" aria-label={t('list.new')} onClick={() => navigate('/neu')}>
          <SquarePen aria-hidden="true" />
        </Button>
        <ListMenu onLogout={() => void store.logout()} />
      </header>
      <NamesBanner />
      {!conversationsLoaded ? (
        <p role="status" className="text-body-medium text-on-surface-variant px-4 py-3">
          {t('app.loading')}
        </p>
      ) : conversations.length === 0 ? (
        <div className="flex flex-col items-start gap-4 px-4 py-6">
          <p className="text-body-large">{t('list.empty')}</p>
          <Button onClick={() => navigate('/neu')}>
            <SquarePen aria-hidden="true" />
            {t('list.new')}
          </Button>
          <p className="text-body-medium text-on-surface-variant">{t('list.privacy')}</p>
        </div>
      ) : (
        <ul className="min-h-0 flex-1 overflow-y-auto pb-4" data-conversation-list>
          {conversations.map((c) => (
            <li key={c.id}>
              <Link
                to={`/c/${c.id}`}
                aria-current={c.id === selected ? 'page' : undefined}
                className={cn(
                  'mx-2 flex min-h-16 items-center gap-3 rounded-full px-4 py-2 outline-offset-2 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring',
                  c.id === selected ? 'bg-secondary-container text-on-secondary-container' : 'hover:bg-on-surface/8',
                )}
              >
                {c.kind === 'group' &&
                  (c.role === null ? (
                    <Users role="img" aria-label={t('list.group')} className="text-on-surface-variant size-5 shrink-0" data-kind="group" />
                  ) : (
                    <BadgeCheck
                      role="img"
                      aria-label={t('list.roleGroup')}
                      className="text-on-surface-variant size-5 shrink-0"
                      data-kind="role-group"
                    />
                  ))}
                <span className="flex min-w-0 flex-1 flex-col">
                  <span className={cn('text-title-medium truncate', c.unread > 0 && !c.muted && 'font-bold')}>{title(c)}</span>
                  <span className="text-body-small text-on-surface-variant">
                    {c.last_message ? listTime(c.last_message.created_at, i18n.language) : t('list.noMessages')}
                  </span>
                </span>
                {c.muted && (
                  <BellOff role="img" aria-label={t('list.muted')} className="text-on-surface-variant size-5 shrink-0" data-muted />
                )}
                {c.unread > 0 && (
                  <span
                    className={cn(
                      'text-label-small flex h-6 min-w-6 items-center justify-center rounded-full px-2',
                      c.muted ? 'bg-surface-container-highest text-on-surface-variant' : 'bg-primary text-on-primary',
                    )}
                    aria-label={t('list.unread', { count: c.unread })}
                    data-unread={c.unread}
                  >
                    {c.unread > 99 ? '99+' : c.unread}
                  </span>
                )}
              </Link>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
