import { useEffect, useMemo, useState } from 'react';
import { useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';
import { DepartmentFields } from '@/components/member-departments';
import { MemberForm, useSubmitError } from '@/components/member-form';
import { PageHeading } from '@/components/page-heading';
import { addMembership, buildTree, flatten, listDepartments, type TreeNode } from '@/lib/departments';
import { formFields, getMemberFields, nextMemberNumber, type DetailField } from '@/lib/member-fields';
import { createMember, MEMBERS_PATH, today, type MemberInput } from '@/lib/members';
import type { MembersNotice } from './members';

/** Router state of the member page after "new" when the department could not be added. */
export interface MemberEditState {
  notice?: 'departmentFailed';
}

/**
 * One step, three fields: no wizard, see the spec. While the club has
 * departments, a department and fee type can be chosen too; the membership
 * starts on the joining day and is added by a second request after the
 * member exists, the same as on the member page. If only that fails, the
 * member page opens and says so.
 */
export function MemberNewPage() {
  const { t, i18n } = useTranslation();
  const navigate = useNavigate();
  const submitError = useSubmitError();
  const details = useDetailFields();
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
  const [tree, setTree] = useState<TreeNode[]>([]);
  const [department, setDepartment] = useState('');
  const [fee, setFee] = useState('');

  useEffect(() => {
    const controller = new AbortController();
    listDepartments(controller.signal).then(
      (list) => !controller.signal.aborted && setTree(flatten(buildTree(list, i18n.language))),
      // Without departments (or the right to read them) the form has three fields.
      () => undefined,
    );
    return () => controller.abort();
  }, [i18n.language]);

  async function save(values: MemberInput) {
    let id: string;
    try {
      id = (await createMember(values)).id;
    } catch (err) {
      return submitError(err).result;
    }
    if (department) {
      try {
        await addMembership(id, { departmentId: department, feeTypeId: fee || null, startedOn: values.joinedOn });
      } catch {
        const state: MemberEditState = { notice: 'departmentFailed' };
        navigate(`${MEMBERS_PATH}/${id}`, { state });
        return;
      }
    }
    const notice: MembersNotice = 'created';
    navigate(MEMBERS_PATH, { state: { notice } });
  }

  return (
    <div className="flex max-w-2xl flex-col gap-6">
      <PageHeading>{t('members.new.title')}</PageHeading>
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
        >
          {tree.length > 0 && (
            <fieldset className="flex flex-col gap-4">
              <legend className="mb-1 text-title-small text-on-surface-variant">{t('departments.member.newLegend')}</legend>
              <DepartmentFields
                tree={tree}
                department={department}
                fee={fee}
                optional
                onChange={(d, f) => {
                  setDepartment(d);
                  setFee(f);
                }}
              />
              {department && <p className="text-body-medium text-on-surface-variant">{t('departments.member.newHint')}</p>}
            </fieldset>
          )}
        </MemberForm>
      )}
    </div>
  );
}

/**
 * The optional fields of the form and, with the membership number, the
 * suggestion of the core; undefined while loading. If they cannot be read,
 * the form has the three fields.
 */
function useDetailFields(): { fields: DetailField[]; number: string } | undefined {
  const [result, setResult] = useState<{ fields: DetailField[]; number: string }>();
  useEffect(() => {
    const controller = new AbortController();
    (async () => {
      let fields: DetailField[] = [];
      let number = '';
      try {
        fields = formFields(await getMemberFields(controller.signal));
        if (fields.includes('member_number')) number = await nextMemberNumber(controller.signal);
      } catch {
        // The fields stay as far as they were read; a missing suggestion leaves the number empty.
      }
      if (!controller.signal.aborted) setResult({ fields, number });
    })();
    return () => controller.abort();
  }, []);
  return result;
}
