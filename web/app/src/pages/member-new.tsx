import { useMemo } from 'react';
import { useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';
import { MemberForm, useSubmitError } from '@/components/member-form';
import { PageHeading } from '@/components/page-heading';
import { createMember, MEMBERS_PATH, today, type MemberInput } from '@/lib/members';
import type { MembersNotice } from './members';

/** One step, three fields: no wizard, see the spec. */
export function MemberNewPage() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const submitError = useSubmitError();
  const initial = useMemo(() => ({ givenName: '', familyName: '', joinedOn: today() }), []);

  async function save(values: MemberInput) {
    try {
      await createMember(values);
    } catch (err) {
      return submitError(err).result;
    }
    const notice: MembersNotice = 'created';
    navigate(MEMBERS_PATH, { state: { notice } });
  }

  return (
    <div className="flex max-w-2xl flex-col gap-6">
      <PageHeading>{t('members.new.title')}</PageHeading>
      <MemberForm initial={initial} submitLabel={t('members.new.submit')} cancelTo={MEMBERS_PATH} onSubmit={save} />
    </div>
  );
}
