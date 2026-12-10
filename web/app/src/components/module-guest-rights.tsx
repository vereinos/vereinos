import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { localText } from '@/lib/roles';
import { IdDetails, IdList } from './id-details';
import { Description } from './description';

/**
 * The guest rights as a list by name in the language of the UI; one
 * without a name as "Another right". The IDs stand under "Details".
 */
export function GuestRightList({
  rights,
  names,
  data,
  ids = true,
}: {
  rights: readonly string[];
  names: Record<string, Record<string, string>>;
  data: string;
  /** false: no "Details" with the IDs here, they stand under "Details" elsewhere. */
  ids?: boolean;
}) {
  const { t, i18n } = useTranslation();
  return (
    <>
      <ul className="list-disc ps-5 text-body-medium" data-guest-right-list={data}>
        {rights.map((r) => (
          <li key={r} data-guest-right={r}>
            {localText(names[r], i18n.language) ?? t('modules.wizard.otherRight')}
          </li>
        ))}
      </ul>
      {ids && rights.length > 0 && (
        <IdDetails data-guest-right-ids={data}>
          <IdList ids={rights} />
        </IdDetails>
      )}
    </>
  );
}

/**
 * "Guests" in the consent of adding a module: the rights a host may pass
 * on to guests (provides.guest_rights), with what that means. Nothing
 * without guest rights.
 */
export function GuestRightsSection({
  rights,
  names,
  ids = true,
  fold = true,
}: {
  rights: readonly string[];
  names: Record<string, Record<string, string>>;
  ids?: boolean;
  /** false in the install assistant: what guests may do is part of the decision. */
  fold?: boolean;
}) {
  const { t } = useTranslation();
  const titleId = useId();
  if (rights.length === 0) return null;
  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-1" data-guest-rights="">
      <h4 id={titleId} className="text-label-large text-on-surface-variant">
        {t('modules.guestRights.title')}
      </h4>
      {fold ? (
        <Description className="text-body-medium text-on-surface-variant">{t('modules.guestRights.intro')}</Description>
      ) : (
        <p className="text-body-medium text-on-surface-variant">{t('modules.guestRights.intro')}</p>
      )}
      <GuestRightList rights={rights} names={names} data="install" ids={ids} />
    </section>
  );
}
