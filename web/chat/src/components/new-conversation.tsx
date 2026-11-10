import { ArrowLeft, ChevronRight, Users } from 'lucide-react';
import { useEffect, useId, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { useChat } from '@/lib/context';
import { NamesBanner } from './names-banner';

/** Folds case and accents, so "zoe" finds "Zoë". */
function fold(text: string, lang: string): string {
  return text.normalize('NFD').replace(/\p{Diacritic}/gu, '').toLocaleLowerCase(lang);
}

const ERRORS = new Set(['unknown_subject', 'network', 'not_signed_in', 'rate_limited']);

/**
 * Choose a person; a click opens the direct conversation with them. Above
 * the search, for a person with at least one role, the way to the group of
 * a role.
 */
export function NewConversation({ compact }: { compact: boolean }) {
  const { t, i18n } = useTranslation();
  const [{ people, me, roles }, store] = useChat();
  const navigate = useNavigate();
  const [query, setQuery] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const searchId = useId();

  useEffect(() => {
    void store.loadPeople();
    void store.loadRoles();
  }, [store]);

  const list = useMemo(() => {
    if (people.status !== 'ok') return [];
    const collator = new Intl.Collator(i18n.language, { sensitivity: 'base' });
    const q = fold(query.trim(), i18n.language);
    return people.list
      .filter((p) => p.subject !== me?.subject)
      .filter((p) => q === '' || fold(p.name, i18n.language).includes(q))
      .sort((a, b) => collator.compare(a.name, b.name));
  }, [people, me, query, i18n.language]);

  const start = async (subject: string) => {
    setBusy(true);
    setError(null);
    const res = await store.startDirect(subject);
    setBusy(false);
    if ('id' in res) navigate(`/c/${res.id}`);
    else setError(ERRORS.has(res.error) ? res.error : 'generic');
  };

  const others = people.status === 'ok' ? people.list.filter((p) => p.subject !== me?.subject).length : 0;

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
      {roles.status === 'ok' && roles.list.length > 0 && (
        <Link
          to="/neu/rolle"
          data-role-group
          className="text-body-large hover:bg-on-surface/8 mx-2 mt-2 flex min-h-14 items-center gap-4 rounded-full px-4 outline-offset-2 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring"
        >
          <Users aria-hidden="true" className="text-on-surface-variant size-6 shrink-0" />
          <span className="min-w-0 flex-1">{t('newConversation.roleGroup')}</span>
          <ChevronRight aria-hidden="true" className="text-on-surface-variant size-5 shrink-0" />
        </Link>
      )}
      {people.status === 'loading' && (
        <p role="status" className="text-body-medium text-on-surface-variant p-4">
          {t('app.loading')}
        </p>
      )}
      {people.status === 'unavailable' && (
        <p className="text-body-large p-4" data-people-unavailable>
          {t('newConversation.unavailable')}
        </p>
      )}
      {people.status === 'ok' && (
        <div className="flex min-h-0 flex-1 flex-col gap-2 p-4">
          <label htmlFor={searchId} className="text-label-large">
            {t('newConversation.search')}
          </label>
          <input
            id={searchId}
            type="search"
            value={query}
            autoComplete="off"
            onChange={(e) => setQuery(e.target.value)}
            className="bg-surface-container-highest text-on-surface text-body-large min-h-12 rounded-extra-small px-4 outline-none focus-visible:outline-2 focus-visible:outline-solid focus-visible:outline-ring"
          />
          {error && (
            <p role="alert" className="text-error text-body-medium">
              {t(`errors.${error}`)}
            </p>
          )}
          {others === 0 ? (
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
