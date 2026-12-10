import { useEffect, useMemo, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { TextField } from '@/components/text-field';
import { wrapButtonClass } from '@/components/wrap-button';
import { listAllMembers, sortMembers, type Member } from '@/lib/members';

/** Results shown at most; the search narrows them. */
export const PICKER_MAX = 20;

export type ActiveMembers = { state: 'loading' } | { state: 'error' } | { state: 'ready'; members: Member[] };

/** The active members (GET /api/v1/members), sorted for the UI language. */
export function useActiveMembers(): { members: ActiveMembers; retry: () => void } {
  const { i18n } = useTranslation();
  const [attempt, setAttempt] = useState(0);
  const [members, setMembers] = useState<ActiveMembers>({ state: 'loading' });
  useEffect(() => {
    const controller = new AbortController();
    setMembers({ state: 'loading' });
    listAllMembers(controller.signal).then(
      ({ members: all }) =>
        !controller.signal.aborted &&
        setMembers({ state: 'ready', members: sortMembers(all.filter((m) => m.status === 'active'), i18n.language) }),
      () => !controller.signal.aborted && setMembers({ state: 'error' }),
    );
    return () => controller.abort();
  }, [attempt, i18n.language]);
  return { members, retry: () => setAttempt((n) => n + 1) };
}

/** The members whose given or family name contains every word of query. */
export function matchMembers(members: readonly Member[], query: string, language: string): Member[] {
  const words = query.toLocaleLowerCase(language).split(/\s+/).filter(Boolean);
  return members.filter((m) => {
    const name = `${m.givenName} ${m.familyName}`.toLocaleLowerCase(language);
    return words.every((w) => name.includes(w));
  });
}

/**
 * Search among the active members: a search field and the first PICKER_MAX
 * matches. With onPick each match is a button that picks it; with
 * selected/onToggle each is a checkbox, for choosing several. exclude
 * leaves out members already chosen elsewhere; blocked shows a member
 * with onPick as not choosable, with the reason it returns.
 */
export function MemberPicker({
  members,
  onRetry,
  exclude,
  onPick,
  selected,
  onToggle,
  blocked,
  noneLeft,
}: {
  members: ActiveMembers;
  onRetry: () => void;
  exclude?: ReadonlySet<string>;
  onPick?: (m: Member) => void;
  selected?: ReadonlySet<string>;
  onToggle?: (m: Member, on: boolean) => void;
  blocked?: (m: Member) => ReactNode | null;
  /** The line when no member is left to choose; by default "already in the group". */
  noneLeft?: string;
}) {
  const { t, i18n } = useTranslation();
  const [query, setQuery] = useState('');
  const candidates = useMemo(
    () => (members.state === 'ready' ? members.members.filter((m) => !exclude?.has(m.id)) : []),
    [members, exclude],
  );
  const found = useMemo(() => matchMembers(candidates, query, i18n.language), [candidates, query, i18n.language]);
  const shown = found.slice(0, PICKER_MAX);
  const name = (m: Member) => t('members.list.name', { family: m.familyName, given: m.givenName });

  if (members.state === 'loading') {
    return (
      <p role="status" className="text-body-medium">
        {t('groups.picker.loading')}
      </p>
    );
  }
  if (members.state === 'error') {
    return (
      <div className="flex flex-col items-start gap-3">
        <p role="alert" className="text-body-medium">
          {t('groups.picker.error')}
        </p>
        <Button type="button" variant="outline" className={wrapButtonClass} onClick={onRetry}>
          {t('groups.retry')}
        </Button>
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-3" data-member-picker="">
      <TextField
        type="search"
        label={t('groups.picker.search')}
        name="member_search"
        autoComplete="off"
        spellCheck={false}
        value={query}
        onChange={(e) => setQuery(e.target.value)}
      />
      <p aria-live="polite" aria-atomic="true" className="text-body-small text-on-surface-variant">
        {found.length === 0
          ? candidates.length === 0
            ? (noneLeft ?? t('groups.picker.noneLeft'))
            : t('groups.picker.none')
          : found.length > shown.length
            ? t('groups.picker.more', { shown: shown.length, total: found.length })
            : t('groups.picker.count', { count: found.length })}
      </p>
      {shown.length > 0 && (
        <ul className="flex flex-col" aria-label={t('groups.picker.results')}>
          {shown.map((m) => {
            const reason = onPick && blocked ? blocked(m) : null;
            return (
              <li key={m.id} className="border-b border-outline-variant last:border-b-0">
                {reason ? (
                  <div className="flex min-h-12 flex-col justify-center px-3 py-2" data-picker-blocked={m.id}>
                    <span className="text-body-large text-on-surface-variant wrap-anywhere">{name(m)}</span>
                    <span className="text-body-small text-on-surface-variant">{reason}</span>
                  </div>
                ) : onPick ? (
                  <button
                    type="button"
                    onClick={() => onPick(m)}
                    className="flex min-h-12 w-full items-center rounded-small px-3 py-2 text-start text-body-large wrap-anywhere hover:bg-on-surface/8 focus-visible:outline-3 focus-visible:outline-solid focus-visible:-outline-offset-3 focus-visible:outline-ring"
                  >
                    {name(m)}
                  </button>
                ) : (
                  <label className="flex min-h-12 cursor-pointer items-center gap-3 rounded-small px-3 py-2 text-body-large hover:bg-on-surface/8 has-focus-visible:outline-3 has-focus-visible:outline-solid has-focus-visible:-outline-offset-3 has-focus-visible:outline-ring">
                    <input
                      type="checkbox"
                      checked={selected?.has(m.id) ?? false}
                      onChange={(e) => onToggle?.(m, e.target.checked)}
                      className="size-5 shrink-0 accent-primary"
                    />
                    <span className="wrap-anywhere">{name(m)}</span>
                  </label>
                )}
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
