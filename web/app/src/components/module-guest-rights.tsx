import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { hintName } from '@/lib/modules';

/** The guest rights as a list: name in the language of the UI and the ID below, or the ID alone. */
export function GuestRightList({
  rights,
  names,
  data,
  ids = true,
}: {
  rights: readonly string[];
  names: Record<string, Record<string, string>>;
  data: string;
  /** false: names only; the IDs stand under "Details" elsewhere. */
  ids?: boolean;
}) {
  const { i18n } = useTranslation();
  return (
    <ul className="list-disc ps-5 text-body-medium" data-guest-right-list={data}>
      {rights.map((r) => (
        <li key={r} data-guest-right={r}>
          <span className="flex flex-col">
            <span>{hintName(names[r], r, i18n.language)}</span>
            {ids && names[r] && <code className="text-body-small wrap-anywhere opacity-80">{r}</code>}
          </span>
        </li>
      ))}
    </ul>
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
}: {
  rights: readonly string[];
  names: Record<string, Record<string, string>>;
  ids?: boolean;
}) {
  const { t } = useTranslation();
  const titleId = useId();
  if (rights.length === 0) return null;
  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-1" data-guest-rights="">
      <h4 id={titleId} className="text-label-large text-on-surface-variant">
        {t('modules.guestRights.title')}
      </h4>
      <p className="text-body-medium text-on-surface-variant">{t('modules.guestRights.intro')}</p>
      <GuestRightList rights={rights} names={names} data="install" ids={ids} />
    </section>
  );
}
