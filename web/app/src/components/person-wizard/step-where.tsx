import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { HelpLink } from '@/components/help-link';
import { DepartmentFields } from '@/components/member-departments';
import { helpHref } from '@/lib/help';
import type { TreeNode } from '@/lib/departments';
import type { Group } from '@/lib/groups';
import type { PersonDraft } from '@/lib/person-wizard';
import { cardClass, choiceInputClass, noteClass } from './card';
import { Description } from '../description';

/** Step 2 "Wohin?": department with fee type, and groups kept by hand. */
export function StepWhere({
  draft,
  tree,
  scoped,
  departmentError,
  feeError,
  noDepartment,
  loadFailed,
  onRetry,
  groups,
  groupRoles,
  onChange,
}: {
  draft: PersonDraft;
  /** The departments to choose from: within a scope only its own. */
  tree: TreeNode[];
  /** The account writes members only within a scope: the department is required. */
  scoped: boolean;
  departmentError?: string;
  feeError?: string;
  /** Within a scope, but no department to choose. */
  noDepartment: boolean;
  /** Departments or groups could not be loaded. */
  loadFailed: boolean;
  /** Loads departments and groups again. */
  onRetry: () => void;
  /** The groups kept by hand; null without the right to add members to groups. */
  groups: Group[] | null;
  /** The names of the roles a group brings, by group id; empty without the right to see roles. */
  groupRoles: ReadonlyMap<string, string[]>;
  onChange: (patch: Partial<PersonDraft>) => void;
}) {
  const { t } = useTranslation();

  return (
    <div className="flex flex-col gap-6">
      {(noDepartment || loadFailed) && (
        <div role="note" className={`flex flex-col items-start gap-2 ${noteClass}`} data-no-department={noDepartment && !loadFailed ? '' : undefined} data-load-failed={loadFailed ? '' : undefined}>
          <p>{t(loadFailed ? 'personWizard.where.loadFailed' : 'personWizard.where.noDepartment')}</p>
          <Button type="button" variant="outline" onClick={onRetry}>
            {t('members.list.retry')}
          </Button>
        </div>
      )}
      {scoped && (
        <div className="flex flex-col gap-1">
          <Description className="text-body-medium">{t('personWizard.where.scopeIntro')}</Description>
          <HelpLink href={helpHref('abteilungen', 'abteilungsleitung')}>{t('members.scope.help')}</HelpLink>
        </div>
      )}
      {(scoped || tree.length > 0) && (
        <fieldset className="flex flex-col gap-4">
          <legend className="mb-1 text-title-small text-on-surface-variant">{t('departments.member.newLegend')}</legend>
          <DepartmentFields
            tree={tree}
            department={draft.departmentId}
            fee={draft.feeTypeId}
            optional={!scoped}
            required={scoped}
            departmentError={departmentError}
            feeError={feeError}
            onChange={(d, f) => onChange({ departmentId: d, feeTypeId: f })}
          />
          {draft.departmentId && <p className="text-body-medium text-on-surface-variant">{t('departments.member.newHint')}</p>}
        </fieldset>
      )}
      {groups && groups.length > 0 && <GroupChoice groups={groups} chosen={draft.groupIds} groupRoles={groupRoles} onChange={(groupIds) => onChange({ groupIds })} />}
      {!scoped && !loadFailed && tree.length === 0 && (!groups || groups.length === 0) && <p className="text-body-large">{t('personWizard.where.nothing')}</p>}
    </div>
  );
}

/** The groups kept by hand as cards, each with the roles it brings; also for changing a person. */
export function GroupChoice({
  groups,
  chosen,
  groupRoles,
  onChange,
}: {
  groups: Group[];
  chosen: readonly string[];
  /** The names of the roles a group brings, by group id. */
  groupRoles: ReadonlyMap<string, string[]>;
  onChange: (groupIds: string[]) => void;
}) {
  const { t } = useTranslation();
  const toggle = (id: string, on: boolean) => onChange(on ? [...chosen.filter((g) => g !== id), id] : chosen.filter((g) => g !== id));
  return (
    <fieldset className="flex flex-col gap-3" data-wizard-groups="">
      <legend className="mb-1 text-title-small text-on-surface-variant">{t('personWizard.where.groups')}</legend>
      <Description className="text-body-medium text-on-surface-variant">{t('personWizard.where.groupsText')}</Description>
      {groups.map((g) => {
        const on = chosen.includes(g.id);
        const roles = groupRoles.get(g.id) ?? [];
        return (
          <label key={g.id} className={cardClass(on, false)} data-group-card={g.id}>
            <input type="checkbox" checked={on} onChange={(e) => toggle(g.id, e.target.checked)} className={choiceInputClass} />
            <span className="flex min-w-0 flex-col gap-1">
              <span className="text-title-medium wrap-anywhere">{g.name}</span>
              {roles.length > 0 && (
                <span className="text-body-medium wrap-anywhere" data-group-brings="">
                  {t('personWizard.where.brings', { roles: roles.join(', ') })}
                </span>
              )}
            </span>
          </label>
        );
      })}
    </fieldset>
  );
}
