import { ArrowLeft } from 'lucide-react';
import { useEffect, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, Navigate, useNavigate } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { useChat } from '@/lib/context';
import { useNameText } from './names';

/**
 * The name of the role a group is bound to, from the own roles (loaded
 * once). Null while they load, without the role directory, or when the
 * person no longer holds the role and the reconciliation has not taken
 * her out yet.
 */
export function useRoleName(role: string | null): string | null {
  const [{ roles }, store] = useChat();
  useEffect(() => {
    if (role !== null) store.ensureRoles();
  }, [store, role]);
  if (role === null || roles.status !== 'ok') return null;
  return roles.list.find((r) => r.id === role)?.name ?? null;
}

/**
 * Read-only information on a group: name, description and members, with
 * the lead marked. A role group says that its members come and go with the
 * role; adding, removing and leaving are not offered here.
 */
export function GroupInfo({ id }: { id: number }) {
  const { t, i18n } = useTranslation();
  const [state] = useChat();
  const navigate = useNavigate();
  const name = useNameText();
  const heading = useRef<HTMLHeadingElement>(null);
  const conv = state.conversations.find((c) => c.id === id);
  const roleName = useRoleName(conv?.role ?? null);
  const me = state.me?.subject;

  const shown = conv?.kind === 'group';
  useEffect(() => {
    if (shown) heading.current?.focus();
  }, [id, shown]);

  if (!conv) {
    if (!state.conversationsLoaded) {
      return (
        <p role="status" className="text-body-medium text-on-surface-variant p-4">
          {t('app.loading')}
        </p>
      );
    }
    return (
      <div className="flex flex-col items-start gap-4 p-4">
        <p className="text-body-large">{t('history.notFound')}</p>
        <Button asChild variant="outline">
          <Link to="/">{t('history.back')}</Link>
        </Button>
      </div>
    );
  }
  if (conv.kind !== 'group') return <Navigate to={`/c/${id}`} replace />;

  // The own person first, then the others by name.
  const collator = new Intl.Collator(i18n.language, { sensitivity: 'base' });
  const members = conv.members
    .map((m) => ({ ...m, self: m.subject === me, label: m.subject === me ? t('history.you') : name(m.subject) }))
    .sort((a, b) => Number(b.self) - Number(a.self) || collator.compare(a.label, b.label));

  return (
    <section aria-labelledby="group-info-title" className="flex min-h-0 flex-1 flex-col" data-group-info={id}>
      <header className="border-outline-variant flex min-h-16 items-center gap-1 border-b px-2">
        <Button variant="ghost" size="icon" aria-label={t('groupInfo.back')} onClick={() => navigate(`/c/${id}`)}>
          <ArrowLeft aria-hidden="true" />
        </Button>
        <h2 id="group-info-title" ref={heading} tabIndex={-1} className="text-title-large min-w-0 truncate ps-2 outline-none">
          {t('groupInfo.title')}
        </h2>
      </header>
      <div className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto p-4">
        <div className="flex flex-col gap-1">
          <p className="text-headline-small break-words" data-group-name>
            {conv.name}
          </p>
          {conv.description !== '' && (
            <p className="text-body-large text-on-surface-variant break-words whitespace-pre-wrap" data-group-description>
              {conv.description}
            </p>
          )}
        </div>
        {conv.role && (
          <p className="bg-secondary-container text-on-secondary-container text-body-medium rounded-medium break-words px-4 py-3" data-role-note>
            {roleName === null ? t('groupInfo.roleNoteUnnamed') : t('groupInfo.roleNote', { role: roleName })}
          </p>
        )}
        <section aria-labelledby="group-members-title" className="flex flex-col gap-1">
          <h3 id="group-members-title" className="text-title-medium">
            {t('groupInfo.members', { count: members.length })}
          </h3>
          <ul data-members>
            {members.map((m) => (
              <li key={m.subject} className="flex min-h-12 items-center gap-3" data-member={m.subject}>
                <span className="text-body-large min-w-0 flex-1 truncate">{m.label}</span>
                {m.role === 'lead' && (
                  <span className="text-label-medium text-on-surface-variant shrink-0" data-lead>
                    {t('groupInfo.lead')}
                  </span>
                )}
              </li>
            ))}
          </ul>
        </section>
      </div>
    </section>
  );
}
