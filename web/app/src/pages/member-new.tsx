import { useEffect, useMemo, useState } from 'react';
import { useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { HelpLink } from '@/components/help-link';
import { DepartmentFields, onlyFee } from '@/components/member-departments';
import { MemberForm, useSubmitError, type FieldErrors } from '@/components/member-form';
import { PageHeading } from '@/components/page-heading';
import { buildTree, flatten, listDepartments, type TreeNode } from '@/lib/departments';
import { useGrants } from '@/lib/grants-context';
import { helpHref } from '@/lib/help';
import { formFields, getMemberFields, nextMemberNumber, type DetailField } from '@/lib/member-fields';
import { createMember, MEMBERS_PATH, today, type MemberInput } from '@/lib/members';
import { useMembersWriteScope, type MembersNotice } from './members';

/**
 * One step, no wizard, see the spec. While the club has departments, a
 * department and fee type can be chosen too; the membership starts on the
 * joining day and goes with the same request, so member and membership
 * exist together or not at all. Whoever writes members only within a
 * scope must choose one of its departments (right after the names) and
 * gets no number suggestion, which needs the right club-wide.
 */
export function MemberNewPage() {
  const { t, i18n } = useTranslation();
  const navigate = useNavigate();
  const submitError = useSubmitError();
  const scope = useMembersWriteScope(useGrants());
  const scoped = scope.length > 0;
  const details = useDetailFields(!scoped);
  const initial = useMemo<MemberInput | undefined>(
    () =>
      details && {
        givenName: '',
        familyName: '',
        joinedOn: today(),
        details: details.number ? { member_number: details.number } : {},
      },
    [details],
  );
  const [all, setAll] = useState<TreeNode[]>([]);
  const [listed, setListed] = useState<'loading' | 'done' | 'failed'>('loading');
  const [attempt, setAttempt] = useState(0);
  const [department, setDepartment] = useState('');
  const [fee, setFee] = useState('');
  // Within a scope only its departments; the core checks again.
  const tree = useMemo(() => (scoped ? all.filter((n) => scope.includes(n.department.id)) : all), [all, scope, scoped]);

  useEffect(() => {
    const controller = new AbortController();
    setListed('loading');
    listDepartments(controller.signal).then(
      (list) => {
        if (controller.signal.aborted) return;
        setAll(flatten(buildTree(list, i18n.language)));
        setListed('done');
      },
      // Without departments (or the right to read them) the form has no
      // department field; within a scope the page says so.
      () => !controller.signal.aborted && setListed('failed'),
    );
    return () => controller.abort();
  }, [i18n.language, attempt]);

  // One department in the scope: nothing to choose.
  useEffect(() => {
    if (!scoped || tree.length !== 1) return;
    setDepartment(tree[0]!.department.id);
    setFee(onlyFee(tree[0]));
  }, [scoped, tree]);

  async function save(values: MemberInput) {
    let created;
    try {
      created = await createMember(values, department ? { departmentId: department, feeTypeId: fee || null } : undefined);
    } catch (err) {
      return submitError(err).result;
    }
    // Straight on to the new person's page, where access and roles follow.
    const notice: MembersNotice = 'created';
    navigate(`${MEMBERS_PATH}/${encodeURIComponent(created.id)}`, { state: { notice } });
  }

  function departmentError(code: string | undefined): string | undefined {
    switch (code) {
      case undefined:
        return undefined;
      case 'required':
        return t('departments.errors.departmentRequired');
      case 'unknown':
      case 'other_department':
        return t(`departments.errors.${code}`);
    }
    return t('departments.errors.invalid');
  }

  const showDepartments = scoped || tree.length > 0;
  const noDepartment = scoped && listed !== 'loading' && (listed === 'failed' || tree.length === 0);

  return (
    <div className="flex max-w-2xl flex-col gap-6">
      <PageHeading>{t('members.new.title')}</PageHeading>
      {scoped && (
        <div className="flex flex-col gap-1">
          <p className="text-body-medium">{t('members.new.scopeIntro')}</p>
          <HelpLink href={helpHref('abteilungen', 'abteilungsleitung')}>{t('members.scope.help')}</HelpLink>
        </div>
      )}
      {noDepartment && (
        <div role="note" className="flex flex-col items-start gap-2 rounded-medium bg-secondary-container p-3 text-on-secondary-container" data-no-department="">
          <p className="text-body-medium">{t('members.new.noDepartment')}</p>
          <Button type="button" variant="outline" onClick={() => setAttempt((n) => n + 1)}>
            {t('members.list.retry')}
          </Button>
        </div>
      )}
      {!initial && (
        <p role="status" className="text-body-large">
          {t('admin.loading')}
        </p>
      )}
      {initial && (
        <MemberForm
          initial={initial}
          submitLabel={t('members.new.submit')}
          cancelTo={MEMBERS_PATH}
          onSubmit={save}
          detailFields={details?.fields}
          validate={(): FieldErrors => (scoped && !department ? { departmentId: 'required' } : {})}
          departments={
            showDepartments
              ? {
                  first: scoped,
                  render: (errors, clear) => {
                    const fields = (
                      <>
                        <DepartmentFields
                          tree={tree}
                          department={department}
                          fee={fee}
                          optional={!scoped}
                          required={scoped}
                          departmentError={departmentError(errors.departmentId)}
                          feeError={departmentError(errors.feeTypeId)}
                          onChange={(d, f) => {
                            setDepartment(d);
                            setFee(f);
                            clear('departmentId');
                            clear('feeTypeId');
                          }}
                        />
                        {department && <p className="text-body-medium text-on-surface-variant">{t('departments.member.newHint')}</p>}
                      </>
                    );
                    return scoped ? (
                      fields
                    ) : (
                      <fieldset className="flex flex-col gap-4">
                        <legend className="mb-1 text-title-small text-on-surface-variant">{t('departments.member.newLegend')}</legend>
                        {fields}
                      </fieldset>
                    );
                  },
                }
              : undefined
          }
        />
      )}
    </div>
  );
}

/**
 * The optional fields of the form and, with the membership number and
 * suggest, the suggestion of the core; undefined while loading. If they
 * cannot be read, the form has the three fields.
 */
function useDetailFields(suggest: boolean): { fields: DetailField[]; number: string } | undefined {
  const [result, setResult] = useState<{ fields: DetailField[]; number: string }>();
  useEffect(() => {
    const controller = new AbortController();
    (async () => {
      let fields: DetailField[] = [];
      let number = '';
      try {
        fields = formFields(await getMemberFields(controller.signal));
        if (suggest && fields.includes('member_number')) number = await nextMemberNumber(controller.signal);
      } catch {
        // The fields stay as far as they were read; a missing suggestion leaves the number empty.
      }
      if (!controller.signal.aborted) setResult({ fields, number });
    })();
    return () => controller.abort();
  }, [suggest]);
  return result;
}
