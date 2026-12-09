import { useCallback, useEffect, useId, useMemo, useState } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Check } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { HelpLink } from '@/components/help-link';
import { RoleHolders } from '@/components/role-holders';
import { summaryClass, textLinkClass } from '@/components/text-link';
import { RIGHT_SYSTEM_READ } from '@/lib/domain';
import { grantsHave, useGrants } from '@/lib/grants-context';
import { helpHref } from '@/lib/help';
import { moduleDetailPath, RIGHT_MODULES_MANAGE } from '@/lib/modules';
import { notAllowed, personRights, type RightReason, type ScopedRole } from '@/lib/person-rights';
import { makeRightSentences } from '@/lib/right-sentences';
import { CORE_GROUP, listRightGroups, localText, RIGHT_ACCOUNTS_READ, type PersonRoles, type RightGroup, type Role } from '@/lib/roles';
import { useApiError } from '@/lib/use-api-error';

type Catalog = { state: 'loading' } | { state: 'error' } | { state: 'ready'; groups: RightGroup[] };

const reasonChipClass = 'inline-flex items-center rounded-small bg-secondary-container px-2 py-0.5 text-label-medium text-on-secondary-container wrap-anywhere';

/**
 * "What may <name> do?": the rights of every role of the person as
 * everyday sentences by module, each with why (role, group, role for one
 * department), then the most important things the person may not do. IDs
 * of rights appear only under "Technical rights". Computed in the browser
 * from what the page already knows plus the catalogue; it only explains.
 */
export function PersonRights({
  name,
  principal,
  person,
  scoped,
  groupName,
  mayReadGroups,
  locked = false,
  left = false,
}: {
  name: string;
  /** The account of the person: left out of "Who else has this role?". */
  principal: string;
  person: PersonRoles;
  /** The roles given for one department, with the department as the page names it. */
  scoped: readonly ScopedRole[];
  groupName: (id: string) => string | null;
  mayReadGroups: boolean;
  /** A locked account may do nothing at all. */
  locked?: boolean;
  /** The member has left: roles for a department no longer count. */
  left?: boolean;
}) {
  const { t, i18n } = useTranslation();
  const handleError = useApiError();
  const grants = useGrants();
  const titleId = useId();
  const [catalog, setCatalog] = useState<Catalog>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    if (locked) return;
    const controller = new AbortController();
    setCatalog({ state: 'loading' });
    listRightGroups(controller.signal).then(
      (groups) => !controller.signal.aborted && setCatalog({ state: 'ready', groups }),
      (err: unknown) => {
        if (controller.signal.aborted) return;
        handleError(err);
        setCatalog({ state: 'error' });
      },
    );
    return () => controller.abort();
  }, [attempt, handleError, locked]);

  const groups = catalog.state === 'ready' ? catalog.groups : null;
  const rights = useMemo(
    () => (groups ? personRights({ roles: person.roles, scoped: left ? [] : scoped, catalog: groups, groupName }) : null),
    [groups, person, scoped, groupName, left],
  );
  const sentences = useMemo(() => (groups ? makeRightSentences(groups, t, i18n.language) : null), [groups, t, i18n.language]);
  const reasonText = useReasonText();
  const mayOpenModules = grantsHave(grants, RIGHT_SYSTEM_READ) || grantsHave(grants, RIGHT_MODULES_MANAGE);

  // Every role once, for "Who else has this role?".
  const holderRoles = useMemo(() => {
    const all = new Map<string, Role>();
    for (const r of [...person.roles, ...scoped.map((s) => s.role)]) all.set(r.id, r);
    return [...all.values()];
  }, [person, scoped]);

  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-4 rounded-large bg-surface-container-low p-4" data-person-rights="">
      <h2 id={titleId} className="text-title-large wrap-anywhere">
        {t('people.rights.title', { name })}
      </h2>
      {locked && (
        <p className="text-body-large" data-rights-locked="">
          {t('people.rights.locked', { name })}
        </p>
      )}
      {!locked && catalog.state === 'loading' && (
        <p role="status" className="text-body-medium">
          {t('people.rights.loading')}
        </p>
      )}
      {!locked && catalog.state === 'error' && (
        <div className="flex flex-col items-start gap-3">
          <p role="alert" className="text-body-medium">
            {t('people.rights.loadError')}
          </p>
          <Button variant="outline" onClick={() => setAttempt((n) => n + 1)}>
            {t('members.list.retry')}
          </Button>
        </div>
      )}
      {!locked && rights && sentences && groups && (
        <RightsBody
          rights={rights}
          sentences={sentences}
          groups={groups}
          reasonText={reasonText}
          mayOpenModules={mayOpenModules}
          name={name}
        />
      )}
      {holderRoles.length > 0 && (
        <div className="flex flex-col gap-1" data-person-holders="">
          <p className="text-label-large text-on-surface-variant">{t('people.rights.holdersTitle')}</p>
          {holderRoles.map((role) => (
            <RoleHolders
              key={role.id}
              role={role}
              mayReadAccounts={grantsHave(grants, RIGHT_ACCOUNTS_READ)}
              mayReadGroups={mayReadGroups}
              exclude={principal}
              summary={t('people.rights.holders', { role: role.name })}
              none={t('people.rights.holdersNone')}
            />
          ))}
        </div>
      )}
      <HelpLink href={helpHref('personenseite', 'was-darf')}>{t('people.rights.help')}</HelpLink>
    </section>
  );
}

/** Why the person holds a right, as the chips next to each sentence say it. */
export function useReasonText(): (r: RightReason) => string {
  const { t } = useTranslation();
  return useCallback(
    (r: RightReason) => {
      if (r.kind === 'role') return t('people.rights.reason.role', { role: r.role });
      if (r.kind === 'group') return r.group === null ? t('people.rights.reason.someGroup') : t('people.rights.reason.group', { group: r.group });
      return t('people.rights.reason.scoped', { role: r.role, department: r.department });
    },
    [t],
  );
}

/**
 * The sentences of what a person may do by module, each with its reasons,
 * then "Not: …" and the technical rights. Shared by the person's page and
 * step 5 of the assistant "Person einrichten".
 */
export function RightsBody({
  rights,
  sentences,
  groups,
  reasonText,
  mayOpenModules,
  name,
}: {
  rights: ReadonlyMap<string, RightReason[]>;
  sentences: ReturnType<typeof makeRightSentences>;
  groups: readonly RightGroup[];
  reasonText: (r: RightReason) => string;
  mayOpenModules: boolean;
  name: string;
}) {
  const { t, i18n } = useTranslation();
  const id = useId();
  const grouped = sentences.groupedSentences([...rights.keys()]);
  const not = notAllowed(rights, groups);
  const moduleTitle = (module: string) => localText(groups.find((g) => g.module === module)?.name, i18n.language) ?? module;
  const notTexts = [
    ...not.rights.map((r) => t(`people.rights.not.${r.replaceAll('.', '_')}`)),
    ...not.modules.map((m) => t('people.rights.moduleNot', { module: moduleTitle(m) })),
  ];

  return (
    <>
      {grouped.length === 0 && <p className="text-body-large">{t('people.rights.none', { name })}</p>}
      {grouped.map((g, i) => (
        <div key={g.module} className="flex flex-col gap-2" data-rights-module={g.module}>
          <h3 id={`${id}-${i}`} className="text-title-medium wrap-anywhere">
            {g.module !== CORE_GROUP && mayOpenModules ? (
              <Link to={moduleDetailPath(g.module)} className={textLinkClass}>
                {g.title}
              </Link>
            ) : (
              g.title
            )}
          </h3>
          <ul aria-labelledby={`${id}-${i}`} className="flex flex-col gap-2">
            {g.sentences.map((s) => (
              <li key={s.right} data-right-sentence="" className="flex items-start gap-2 text-body-large">
                <Check aria-hidden="true" className="mt-1 size-5 shrink-0 text-primary" />
                <span className="flex min-w-0 flex-col gap-1">
                  <span className="wrap-anywhere">{s.text}</span>
                  <ul className="flex flex-wrap gap-1">
                    {(rights.get(s.right) ?? []).map((r) => (
                      <li key={reasonText(r)} className={reasonChipClass} data-reason={r.kind}>
                        {reasonText(r)}
                      </li>
                    ))}
                  </ul>
                </span>
              </li>
            ))}
          </ul>
        </div>
      ))}
      {notTexts.length > 0 && (
        <p className="text-body-medium" data-rights-not="">
          {t('people.rights.notLine', { list: notTexts.join(', ') })}
        </p>
      )}
      {grouped.length > 0 && (
        <details className="flex flex-col gap-2 text-body-medium" data-technical-rights="">
          <summary className={summaryClass}>{t('people.rights.technical')}</summary>
          <ul className="flex flex-col gap-1 pt-1">
            {grouped.flatMap((g) =>
              g.sentences.map((s) => (
                <li key={s.right} className="flex flex-wrap gap-x-2">
                  <span className="wrap-anywhere">{s.text}</span>
                  <code translate="no" className="font-mono text-body-small wrap-anywhere">
                    {s.right}
                  </code>
                </li>
              )),
            )}
          </ul>
        </details>
      )}
    </>
  );
}
