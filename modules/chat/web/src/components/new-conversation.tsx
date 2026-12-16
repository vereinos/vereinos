import { ArrowLeft, BadgeCheck, ChevronRight, Users } from 'lucide-react';
import { type ReactNode, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { useChat } from '@/lib/context';
import { NamesBanner } from './names-banner';
import { PeopleSearchField, usePeopleSearch } from './people';

const ERRORS = new Set(['unknown_subject', 'network', 'not_signed_in', 'rate_limited']);

/** An entry above the people: the way to a page that creates a group. */
function Entry({ to, icon, label, data }: { to: string; icon: ReactNode; label: string; data: string }) {
  return (
    <Link
      to={to}
      {...{ [`data-${data}`]: '' }}
      className="text-body-large hover:bg-on-surface/8 flex min-h-14 items-center gap-4 rounded-full px-4 outline-offset-2 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring"
    >
      {icon}
      <span className="min-w-0 flex-1 break-words">{label}</span>
      <ChevronRight aria-hidden="true" className="text-on-surface-variant size-5 shrink-0" />
    </Link>
  );
}

/**
 * Choose a person; a click opens the direct conversation with them. Above
 * the search the way to a new group and, for a person with at least one
 * role, to the group of a role. Entries and people show together once
 * both the roles and the people are there, so nothing moves under the
 * finger.
 */
export function NewConversation({ compact }: { compact: boolean }) {
  const { t } = useTranslation();
  const [{ people, roles }, store] = useChat();
  const navigate = useNavigate();
  const [query, setQuery] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    void store.loadPeople();
    void store.loadRoles();
  }, [store]);

  const { others, list } = usePeopleSearch(query);

  const start = async (subject: string) => {
    setBusy(true);
    setError(null);
    const res = await store.startDirect(subject);
    setBusy(false);
    if ('id' in res) navigate(`/c/${res.id}`);
    else setError(ERRORS.has(res.error) ? res.error : 'generic');
  };

  const loading = people.status === 'loading' || roles.status === 'loading';

  return (
    <section aria-labelledby="new-title" className="flex min-h-0 flex-1 flex-col">
      <header className="border-outline-variant flex min-h-16 items-center gap-1 border-b px-2">
        {compact && (
          <Button variant="ghost" size="icon" aria-label={t('history.back')} onClick={() => navigate('/')}>
            <ArrowLeft aria-hidden="true" />
          </Button>
        )}
        <h2 id="new-title" className="text-title-large px-2">
          {t('newConversation.title')}
        </h2>
      </header>
      <NamesBanner />
      {loading ? (
        <p role="status" className="text-body-medium text-on-surface-variant p-4">
          {t('app.loading')}
        </p>
      ) : (
        <div className="mx-2 mt-2 flex flex-col" data-entries>
          <Entry
            to="/neu/gruppe"
            data="new-group"
            icon={<Users aria-hidden="true" className="text-on-surface-variant size-6 shrink-0" />}
            label={t('newConversation.group')}
          />
          {roles.status === 'ok' && roles.list.length > 0 && (
            <Entry
              to="/neu/rolle"
              data="role-group"
              icon={<BadgeCheck aria-hidden="true" className="text-on-surface-variant size-6 shrink-0" />}
              label={t('newConversation.roleGroup')}
            />
          )}
        </div>
      )}
      {!loading && people.status === 'unavailable' && (
        <p className="text-body-large p-4" data-people-unavailable>
          {t('newConversation.unavailable')}
        </p>
      )}
      {!loading && people.status === 'ok' && (
        <div className="flex min-h-0 flex-1 flex-col gap-2 p-4">
          <PeopleSearchField value={query} onChange={setQuery} label={t('newConversation.search')} />
          {error && (
            <p role="alert" className="text-error text-body-medium">
              {t(`errors.${error}`)}
            </p>
          )}
          {others.length === 0 ? (
            <p className="text-body-medium text-on-surface-variant">{t('newConversation.nobody')}</p>
          ) : list.length === 0 ? (
            <p role="status" className="text-body-medium text-on-surface-variant">
              {t('newConversation.none')}
            </p>
          ) : (
            <ul className="min-h-0 flex-1 overflow-y-auto" data-people>
              {list.map((p) => (
                <li key={p.subject}>
                  <button
                    type="button"
                    disabled={busy}
                    aria-label={t('newConversation.start', { name: p.name })}
                    onClick={() => void start(p.subject)}
                    className="text-body-large hover:bg-on-surface/8 flex min-h-12 w-full items-center rounded-full px-4 text-start outline-offset-2 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring disabled:opacity-38"
                  >
                    {p.name}
                  </button>
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
    </section>
  );
}
