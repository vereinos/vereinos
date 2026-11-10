import { ArrowLeft, X } from 'lucide-react';
import { type FormEvent, useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Label } from '@vereinos/ui/components/label';
import { Textarea } from '@vereinos/ui/components/textarea';
import { length, MAX_DESCRIPTION, MAX_NAME } from '@/lib/api';
import { useChat } from '@/lib/context';
import { errorKey } from './errors';
import { PeopleSearchField, usePeopleSearch } from './people';

/** Errors with a text of their own; anything else is errors.generic. */
const ERRORS = new Set(['unknown_subject', 'directory_unavailable', 'rate_limited', 'network']);

/**
 * Creates a group by hand: one form, no wizard. Name, description and the
 * people from the directory (without oneself); nobody else is needed. The
 * draft and the choice live in this page only and go with it.
 */
export function NewGroup({ compact }: { compact: boolean }) {
  const { t } = useTranslation();
  const [{ people }, store] = useChat();
  const navigate = useNavigate();
  const heading = useRef<HTMLHeadingElement>(null);
  const ids = { name: useId(), description: useId(), hint: useId() };
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [query, setQuery] = useState('');
  const [chosen, setChosen] = useState<ReadonlySet<string>>(new Set());
  const [busy, setBusy] = useState(false);
  // Guards against a second submit before the disabled button renders.
  const sending = useRef(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    heading.current?.focus();
    void store.loadPeople();
  }, [store]);

  const { others, list } = usePeopleSearch(query);
  // Only people still in the directory count: after unknown_subject it is loaded anew.
  const picked = others.filter((p) => chosen.has(p.subject));

  const toggle = (subject: string, on: boolean) => {
    setChosen((cur) => {
      const next = new Set(cur);
      if (on) next.add(subject);
      else next.delete(subject);
      return next;
    });
  };

  const trimmed = name.trim();
  const nameOK = trimmed !== '' && length(trimmed) <= MAX_NAME;
  const descriptionOK = length(description.trim()) <= MAX_DESCRIPTION;

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (!nameOK || !descriptionOK || sending.current) return;
    sending.current = true;
    setBusy(true);
    setError(null);
    const res = await store.createGroup(
      trimmed,
      description.trim(),
      picked.map((p) => p.subject),
    );
    sending.current = false;
    setBusy(false);
    if ('id' in res) {
      navigate(`/c/${res.id}`);
      return;
    }
    setError(ERRORS.has(res.error) ? res.error : 'generic');
    if (res.error === 'unknown_subject') void store.loadPeople();
  };

  const cancel = () => navigate('/neu');

  return (
    <section aria-labelledby="new-group-title" className="flex min-h-0 flex-1 flex-col" data-new-group-page>
      <header className="border-outline-variant flex min-h-16 items-center gap-1 border-b px-2">
        {compact && (
          <Button variant="ghost" size="icon" aria-label={t('newGroup.back')} onClick={cancel}>
            <ArrowLeft aria-hidden="true" />
          </Button>
        )}
        <h2 id="new-group-title" ref={heading} tabIndex={-1} className="text-title-large min-w-0 truncate px-2 outline-none">
          {t('newGroup.title')}
        </h2>
      </header>
      <form className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto p-4" onSubmit={(e) => void submit(e)} noValidate>
        <div className="flex flex-col gap-1">
          <Label htmlFor={ids.name}>{t('newGroup.name')}</Label>
          <Input
            id={ids.name}
            value={name}
            maxLength={MAX_NAME * 2}
            autoComplete="off"
            required
            aria-invalid={(name !== '' && !nameOK) || undefined}
            aria-describedby={name !== '' && !nameOK ? `${ids.name}-error` : undefined}
            onChange={(e) => setName(e.target.value)}
          />
          {name !== '' && !nameOK && (
            <p id={`${ids.name}-error`} className="text-error text-body-small">
              {t(trimmed === '' ? 'newGroup.nameEmpty' : 'newGroup.nameTooLong', { max: MAX_NAME })}
            </p>
          )}
        </div>
        <div className="flex flex-col gap-1">
          <Label htmlFor={ids.description}>{t('newGroup.description')}</Label>
          <Textarea
            id={ids.description}
            value={description}
            maxLength={MAX_DESCRIPTION * 2}
            aria-invalid={!descriptionOK || undefined}
            aria-describedby={descriptionOK ? undefined : `${ids.description}-error`}
            onChange={(e) => setDescription(e.target.value)}
          />
          {!descriptionOK && (
            <p id={`${ids.description}-error`} className="text-error text-body-small">
              {t('newGroup.descriptionTooLong', { max: MAX_DESCRIPTION })}
            </p>
          )}
        </div>
        <fieldset className="flex min-w-0 flex-col gap-2">
          <legend className="text-title-small mb-1">{t('newGroup.people')}</legend>
          {picked.length > 0 && (
            <ul className="flex flex-wrap gap-2" aria-label={t('newGroup.chosen', { count: picked.length })} data-chosen>
              {picked.map((p) => (
                <li
                  key={p.subject}
                  className="border-outline-variant text-label-large flex min-h-12 max-w-full items-center gap-1 rounded-small border ps-3"
                  data-chip={p.subject}
                >
                  <span className="min-w-0 truncate">{p.name}</span>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    aria-label={t('newGroup.unchoose', { name: p.name })}
                    onClick={() => toggle(p.subject, false)}
                  >
                    <X aria-hidden="true" />
                  </Button>
                </li>
              ))}
            </ul>
          )}
          {people.status === 'loading' && (
            <p role="status" className="text-body-medium text-on-surface-variant">
              {t('app.loading')}
            </p>
          )}
          {people.status === 'unavailable' && <p className="text-body-large">{t('newConversation.unavailable')}</p>}
          {people.status === 'ok' &&
            (others.length === 0 ? (
              <p className="text-body-medium text-on-surface-variant">{t('newGroup.nobody')}</p>
            ) : (
              <>
                <PeopleSearchField value={query} onChange={setQuery} label={t('newConversation.search')} />
                {list.length === 0 ? (
                  <p role="status" className="text-body-medium text-on-surface-variant">
                    {t('newConversation.none')}
                  </p>
                ) : (
                  <ul className="flex flex-col" data-people>
                    {list.map((p) => (
                      <li key={p.subject}>
                        <label className="text-body-large hover:bg-on-surface/8 flex min-h-12 cursor-pointer items-center gap-3 rounded-full px-4">
                          <input
                            type="checkbox"
                            value={p.subject}
                            checked={chosen.has(p.subject)}
                            onChange={(e) => toggle(p.subject, e.target.checked)}
                            className="accent-primary size-5 shrink-0"
                          />
                          <span className="min-w-0 break-words">{p.name}</span>
                        </label>
                      </li>
                    ))}
                  </ul>
                )}
              </>
            ))}
        </fieldset>
        <p id={ids.hint} className="text-body-medium text-on-surface-variant" data-history-hint>
          {t('newGroup.hint')}
        </p>
        {error && (
          <p role="alert" className="text-error text-body-medium" data-new-group-error>
            {t(errorKey(error))}
          </p>
        )}
        <div className="flex flex-wrap gap-2">
          <Button type="submit" disabled={!nameOK || !descriptionOK || busy} aria-describedby={ids.hint}>
            {t(busy ? 'newGroup.creating' : 'newGroup.create')}
          </Button>
          <Button type="button" variant="ghost" onClick={cancel}>
            {t('newGroup.cancel')}
          </Button>
        </div>
      </form>
    </section>
  );
}
