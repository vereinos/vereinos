import { ArrowLeft, UserPlus } from 'lucide-react';
import { useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Navigate, useNavigate } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { useChat } from '@/lib/context';
import { GroupMissing, infoErrorKey, leads } from './group-info';
import { PeopleSearchField, usePeopleSearch } from './people';

/**
 * Adds people to a plain group, for its lead: the search of "Neues
 * Gespräch" without the members; a click adds, and a line under the
 * search, also a live region, says so until the next action.
 */
export function AddMembers({ id }: { id: number }) {
  const { t } = useTranslation();
  const [state, store] = useChat();
  const navigate = useNavigate();
  const heading = useRef<HTMLHeadingElement>(null);
  const search = useRef<HTMLInputElement>(null);
  const conv = state.conversations.find((c) => c.id === id);
  const [query, setQuery] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [announce, setAnnounce] = useState('');
  const [added, setAdded] = useState(0);

  const members = useMemo(() => new Set(conv?.members.map((m) => m.subject)), [conv]);
  const { others, list } = usePeopleSearch(query, members);

  const shown = conv?.kind === 'group' && conv.role === null;
  useEffect(() => {
    if (shown) heading.current?.focus();
    void store.loadPeople();
  }, [store, id, shown]);

  // The button went with the person: the search is where the next one
  // starts, or the heading when nobody is left to add.
  useEffect(() => {
    if (added > 0) (search.current ?? heading.current)?.focus();
  }, [added]);

  if (!conv) return <GroupMissing loaded={state.conversationsLoaded} />;
  if (!shown) return <Navigate to={`/c/${id}/info`} replace />;
  const lead = leads(conv, state.me?.subject);

  const add = async (subject: string, name: string) => {
    if (busy) return;
    setBusy(true);
    setError(null);
    setAnnounce('');
    const failed = await store.addMember(id, subject);
    setBusy(false);
    if (failed === null) {
      setAnnounce(t('addMembers.added', { name }));
      setAdded((n) => n + 1);
      return;
    }
    setError(failed);
    if (failed === 'unknown_subject') void store.loadPeople();
  };

  return (
    <section aria-labelledby="add-members-title" className="flex min-h-0 flex-1 flex-col" data-add-members-page>
      <header className="border-outline-variant flex min-h-16 items-center gap-1 border-b px-2">
        <Button variant="ghost" size="icon" aria-label={t('addMembers.back')} onClick={() => navigate(`/c/${id}/info`)}>
          <ArrowLeft aria-hidden="true" />
        </Button>
        <h2 id="add-members-title" ref={heading} tabIndex={-1} className="text-title-large min-w-0 truncate ps-2 outline-none">
          {t('addMembers.title')}
        </h2>
      </header>
      <div className="flex min-h-0 flex-1 flex-col gap-2 overflow-y-auto p-4">
        <p className="text-title-medium min-w-0 break-words" data-group-name>
          {conv.name}
        </p>
        <p className="text-body-medium text-on-surface-variant" data-history-hint>
          {t('newGroup.hint')}
        </p>
        {error && (
          <p role="alert" className="text-error text-body-medium" data-add-members-error>
            {t(infoErrorKey(error))}
          </p>
        )}
        {lead && state.people.status === 'ok' && others.length > 0 && (
          <PeopleSearchField
            value={query}
            onChange={(q) => {
              setQuery(q);
              setAnnounce('');
            }}
            label={t('newConversation.search')}
            inputRef={search}
          />
        )}
        {/* Always there, so screen readers hear the change; empty until something was added. */}
        <p role="status" className="text-body-medium text-primary break-words" data-announce>
          {announce}
        </p>
        {!lead ? (
          <p className="text-body-large">{t('addMembers.notLead')}</p>
        ) : state.people.status === 'loading' ? (
          <p role="status" className="text-body-medium text-on-surface-variant">
            {t('app.loading')}
          </p>
        ) : state.people.status === 'unavailable' ? (
          <p className="text-body-large">{t('newConversation.unavailable')}</p>
        ) : others.length === 0 ? (
          <p className="text-body-medium text-on-surface-variant">{t('addMembers.nobody')}</p>
        ) : list.length === 0 ? (
          <p role="status" className="text-body-medium text-on-surface-variant">
            {t('newConversation.none')}
          </p>
        ) : (
          <ul className="flex flex-col" data-people>
            {list.map((p) => (
              <li key={p.subject}>
                <button
                  type="button"
                  disabled={busy}
                  aria-label={t('addMembers.add', { name: p.name })}
                  onClick={() => void add(p.subject, p.name)}
                  className="text-body-large hover:bg-on-surface/8 flex min-h-12 w-full items-center gap-3 rounded-full px-4 text-start outline-offset-2 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring disabled:opacity-38"
                >
                  <span className="min-w-0 flex-1 break-words">{p.name}</span>
                  <UserPlus aria-hidden="true" className="text-on-surface-variant size-5 shrink-0" />
                </button>
              </li>
            ))}
          </ul>
        )}
        <div className="pt-2">
          <Button type="button" variant="outline" onClick={() => navigate(`/c/${id}/info`)}>
            {t('addMembers.done')}
          </Button>
        </div>
      </div>
    </section>
  );
}
