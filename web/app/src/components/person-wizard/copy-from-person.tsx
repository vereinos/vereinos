import { useEffect, useMemo, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { Dialog } from '@/components/dialog';
import { TextField } from '@/components/text-field';
import { wrapButtonClass } from '@/components/wrap-button';
import { listAccounts, MAX_INVITE_ROLES, type AdminAccount } from '@/lib/accounts';
import { pathText, type TreeNode } from '@/lib/departments';
import { listMemberGroups } from '@/lib/groups';
import { copyPlan, type CopyPlan, type SkippedRole } from '@/lib/person-copy';
import type { RoleCard, RoleChoice } from '@/lib/person-wizard';
import { personRoles } from '@/lib/roles';
import { useApiError } from '@/lib/use-api-error';
import { cardReasonKey, useCardName } from './step-roles';
import { Description } from '../description';

/** Accounts shown at most; the search narrows them. */
const SHOWN_MAX = 20;

type Accounts = { state: 'loading' } | { state: 'error' } | { state: 'ready'; list: AdminAccount[] };
type Source =
  | { state: 'loading'; account: AdminAccount }
  | { state: 'error'; account: AdminAccount }
  | { state: 'ready'; account: AdminAccount; plan: CopyPlan; names: Map<string, string> };

/**
 * "Wie bei einer anderen Person einrichten" in step 3: choose a person with
 * access, see what is taken over and what is not (with the reason), and
 * "Übernehmen" replaces the roles of step 3 and adds the groups of step 2.
 * Everything about the other person stays in this component's memory;
 * onApply gets ids only, so nothing of them reaches the draft. While
 * onUndo is given, "Zurücksetzen" next to the line of what was taken over
 * brings back the choice from before.
 */
export function CopyFromPerson({
  open,
  cards,
  offered,
  tree,
  groupsRead,
  onClose,
  onApply,
  onUndo,
  changes,
}: {
  open: boolean;
  /** The cards of step 3: what the account may give. */
  cards: readonly RoleCard[];
  /** The groups step 2 offers; null when it offers none. */
  offered: ReadonlySet<string> | null;
  tree: readonly TreeNode[];
  /** Whether the groups of the other person can be read (core.groups.read). */
  groupsRead: boolean;
  onClose: () => void;
  onApply: (roles: RoleChoice[], groupIds: string[]) => void;
  /** Restores the choice from before "Übernehmen"; undefined once anything else changed. */
  onUndo?: () => void;
  /** Counts the changes made in step 2 and 3 by hand; each one drops the line "zurückgesetzt". */
  changes: number;
}) {
  const { t, i18n } = useTranslation();
  const handleError = useApiError();
  const cardName = useCardName();
  const [accounts, setAccounts] = useState<Accounts>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [query, setQuery] = useState('');
  const [source, setSource] = useState<Source | null>(null);
  const [applied, setApplied] = useState('');
  const [undone, setUndone] = useState(false);
  const undoneRef = useRef<HTMLParagraphElement>(null);
  // The button goes with the click: the focus moves to the line saying what happened, not to the page.
  useEffect(() => {
    if (undone) undoneRef.current?.focus();
  }, [undone]);
  useEffect(() => setUndone(false), [changes]);

  useEffect(() => {
    if (!open) return;
    setQuery('');
    setSource(null);
    setApplied('');
    setUndone(false);
    const controller = new AbortController();
    setAccounts({ state: 'loading' });
    listAccounts(controller.signal).then(
      (list) => {
        if (controller.signal.aborted) return;
        const collator = new Intl.Collator(i18n.language, { sensitivity: 'base', numeric: true });
        const people = list.filter((a) => a.kind === 'regular' && a.status === 'active').sort((a, b) => collator.compare(a.displayName, b.displayName));
        setAccounts({ state: 'ready', list: people });
      },
      (err: unknown) => {
        if (controller.signal.aborted) return;
        handleError(err);
        setAccounts({ state: 'error' });
      },
    );
    return () => controller.abort();
  }, [open, attempt, handleError, i18n.language]);

  async function pick(account: AdminAccount) {
    setSource({ state: 'loading', account });
    try {
      const [held, groups] = await Promise.all([
        personRoles(account.id),
        account.memberId && groupsRead ? listMemberGroups(account.memberId) : Promise.resolve(null),
      ]);
      const plan = copyPlan(held.roles, held.scoped, groups, cards, offered);
      const names = new Map<string, string>();
      for (const r of held.roles) names.set(r.id, r.name);
      for (const g of groups ?? []) names.set(`group:${g.id}`, g.name);
      setSource((s) => (s?.account.id === account.id ? { state: 'ready', account, plan, names } : s));
    } catch (err) {
      handleError(err);
      setSource((s) => (s?.account.id === account.id ? { state: 'error', account } : s));
    }
  }

  const found = useMemo(() => {
    if (accounts.state !== 'ready') return [];
    const words = query.toLocaleLowerCase(i18n.language).split(/\s+/).filter(Boolean);
    return accounts.list.filter((a) => words.every((w) => a.displayName.toLocaleLowerCase(i18n.language).includes(w)));
  }, [accounts, query, i18n.language]);

  const roleName = (id: string, names: Map<string, string>) => {
    const card = cards.find((c) => c.id === id);
    return (card && cardName(card)) || names.get(id) || t('personCopy.unknownRole');
  };
  const departmentName = (id: string) => {
    const node = tree.find((n) => n.department.id === id);
    return node ? pathText(node.path) : t('departments.member.unknownDepartment');
  };
  const roleText = (r: { role: string; department?: string }, names: Map<string, string>) =>
    r.department ? t('personWizard.check.roleScoped', { role: roleName(r.role, names), department: departmentName(r.department) }) : roleName(r.role, names);
  const skipText = (s: SkippedRole) =>
    s.reason === 'notGrantable' && s.cardReason ? t(cardReasonKey(s.cardReason)) : t(`personCopy.reason.${s.reason}`, { count: MAX_INVITE_ROLES });

  function apply() {
    if (source?.state !== 'ready') return;
    const { plan } = source;
    onApply(plan.roles, plan.groups);
    setApplied(t('personCopy.applied', { roles: plan.roles.length, groups: plan.groups.length }));
    setUndone(false);
    onClose();
  }

  const cancel = (
    <Button type="button" variant="ghost" className={wrapButtonClass} onClick={onClose}>
      {t('personCopy.cancel')}
    </Button>
  );

  const dialog = (
    <Dialog open={open} title={t('personCopy.title')} onClose={onClose} step={source ? 'plan' : 'choose'}>
      {open && !source && (
        <div className="flex flex-col gap-4" data-copy-choose="">
          <Description className="text-body-medium">{t('personCopy.intro')}</Description>
          {accounts.state === 'loading' && (
            <p role="status" className="text-body-medium">
              {t('personCopy.loading')}
            </p>
          )}
          {accounts.state === 'error' && (
            <div className="flex flex-col items-start gap-3">
              <p role="alert" className="text-body-medium">
                {t('personCopy.loadError')}
              </p>
              <Button type="button" variant="outline" className={wrapButtonClass} onClick={() => setAttempt((n) => n + 1)}>
                {t('personCopy.retry')}
              </Button>
            </div>
          )}
          {accounts.state === 'ready' && (
            <>
              <TextField
                type="search"
                label={t('personCopy.search')}
                name="copy_search"
                autoComplete="off"
                spellCheck={false}
                value={query}
                onChange={(e) => setQuery(e.target.value)}
              />
              <p aria-live="polite" aria-atomic="true" className="text-body-small text-on-surface-variant">
                {found.length === 0 ? t(query.trim() ? 'personCopy.none' : 'personCopy.noneAtAll') : t('personCopy.count', { count: found.length })}
              </p>
              {found.length > 0 && (
                <ul className="flex flex-col" aria-label={t('personCopy.results')}>
                  {found.slice(0, SHOWN_MAX).map((a) => (
                    <li key={a.id} className="border-b border-outline-variant last:border-b-0">
                      <button
                        type="button"
                        onClick={() => void pick(a)}
                        data-copy-source={a.id}
                        className="flex min-h-12 w-full items-center rounded-small px-3 py-2 text-start text-body-large wrap-anywhere hover:bg-on-surface/8 focus-visible:outline-3 focus-visible:outline-solid focus-visible:-outline-offset-3 focus-visible:outline-ring"
                      >
                        {a.displayName}
                      </button>
                    </li>
                  ))}
                </ul>
              )}
            </>
          )}
          <div className="flex justify-end">{cancel}</div>
        </div>
      )}
      {open && source && (
        <div className="flex flex-col gap-4" data-copy-plan={source.state}>
          <p className="text-body-large wrap-anywhere">{t('personCopy.from', { name: source.account.displayName })}</p>
          {source.state === 'loading' && (
            <p role="status" className="text-body-medium">
              {t('personCopy.loadingPerson')}
            </p>
          )}
          {source.state === 'error' && (
            <div className="flex flex-col items-start gap-3">
              <p role="alert" className="text-body-medium">
                {t('personCopy.loadPersonError')}
              </p>
              <Button type="button" variant="outline" className={wrapButtonClass} onClick={() => void pick(source.account)}>
                {t('personCopy.retry')}
              </Button>
            </div>
          )}
          {source.state === 'ready' && (
            <>
              <section className="flex flex-col gap-2" data-copy-taken="">
                <h3 className="text-title-medium">{t('personCopy.taken')}</h3>
                {source.plan.roles.length + source.plan.groups.length === 0 ? (
                  <p className="text-body-medium">{t('personCopy.takenNone')}</p>
                ) : (
                  <ul className="flex list-disc flex-col gap-1 ps-6 text-body-medium">
                    {source.plan.roles.map((r) => (
                      <li key={`${r.role}:${r.department ?? ''}`} className="wrap-anywhere" data-copy-role={r.role}>
                        {roleText(r, source.names)}
                      </li>
                    ))}
                    {source.plan.groups.map((id) => (
                      <li key={id} className="wrap-anywhere" data-copy-group={id}>
                        {t('personCopy.group', { name: source.names.get(`group:${id}`) ?? '' })}
                      </li>
                    ))}
                  </ul>
                )}
              </section>
              {source.plan.skippedRoles.length + source.plan.skippedGroups.length > 0 && (
                <section className="flex flex-col gap-2" data-copy-skipped="">
                  <h3 className="text-title-medium">{t('personCopy.skipped')}</h3>
                  <ul className="flex flex-col gap-2 text-body-medium">
                    {source.plan.skippedRoles.map((s, i) => (
                      <li key={`r${i}`} className="flex flex-col wrap-anywhere" data-copy-skip={s.reason}>
                        <span>{roleText(s, source.names)}</span>
                        <span className="text-body-small text-on-surface-variant">{skipText(s)}</span>
                      </li>
                    ))}
                    {source.plan.skippedGroups.map((g) => (
                      <li key={g.id} className="flex flex-col wrap-anywhere" data-copy-skip-group={g.reason}>
                        <span>{t('personCopy.group', { name: g.name })}</span>
                        <span className="text-body-small text-on-surface-variant">{t(`personCopy.groupReason.${g.reason}`)}</span>
                      </li>
                    ))}
                  </ul>
                </section>
              )}
              <p className="text-body-medium text-on-surface-variant">{t('personCopy.replaces')}</p>
            </>
          )}
          <div className="flex flex-wrap justify-end gap-2">
            <Button type="button" variant="ghost" className={wrapButtonClass} onClick={() => setSource(null)}>
              {t('personCopy.other')}
            </Button>
            {cancel}
            <Button
              type="button"
              className={`${wrapButtonClass} aria-disabled:opacity-38`}
              aria-disabled={source.state !== 'ready' || undefined}
              onClick={apply}
              data-copy-apply=""
            >
              {t('personCopy.apply')}
            </Button>
          </div>
        </div>
      )}
    </Dialog>
  );

  return (
    <>
      <div className={cn('flex flex-wrap items-center gap-2', !applied && 'hidden')}>
        <p role="status" className="text-body-medium empty:hidden" data-copy-applied="">
          {undone ? '' : applied}
        </p>
        {applied && !undone && onUndo && (
          <Button
            type="button"
            variant="outline"
            className={wrapButtonClass}
            onClick={() => {
              onUndo();
              setUndone(true);
            }}
            data-copy-undo=""
          >
            {t('personCopy.undo')}
          </Button>
        )}
        <p ref={undoneRef} role="status" tabIndex={-1} className="text-body-medium empty:hidden focus:outline-hidden" data-copy-undone="">
          {undone ? t('personCopy.undone') : ''}
        </p>
      </div>
      {/* In body: the assistant is a form, and a dialog must not sit inside it. */}
      {createPortal(dialog, document.body)}
    </>
  );
}
