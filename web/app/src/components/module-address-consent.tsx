import { useTranslation } from 'react-i18next';
import { cn } from '@vereinos/ui/lib/utils';
import { helpHref } from '@/lib/help';
import { HelpLink } from './help-link';

/**
 * The box below the rights of a module that wants to read postal
 * addresses of members: what that means and the tick the person must set
 * before "Install", "Update" or "Set up" goes. isNew (update) says that
 * the version brings the permission.
 */
export function AddressConsentBox({
  checked,
  onChange,
  isNew = false,
}: {
  checked: boolean;
  onChange: (on: boolean) => void;
  isNew?: boolean;
}) {
  const { t } = useTranslation();
  return (
    <section
      className="flex min-w-0 flex-col gap-2 rounded-medium bg-tertiary-container p-3 text-on-tertiary-container"
      data-address-consent=""
    >
      {isNew && <p className="text-label-large">{t('modules.update.addressNew')}</p>}
      <p className="min-w-0 text-body-medium wrap-anywhere">{t('modules.permissions.core_register_address')}</p>
      <label
        className={cn(
          'flex min-h-12 cursor-pointer items-start gap-3 rounded-small px-1 py-1 text-body-large',
          'has-focus-visible:outline-3 has-focus-visible:outline-solid has-focus-visible:outline-ring',
        )}
      >
        <input
          type="checkbox"
          checked={checked}
          aria-required="true"
          onChange={(e) => onChange(e.target.checked)}
          className="mt-1 size-5 shrink-0 accent-primary"
          data-address-consent-check=""
        />
        <span className="min-w-0 wrap-anywhere">{t('modules.addDialog.addressConsent')}</span>
      </label>
      <HelpLink href={helpHref('module', 'installieren')} className="text-on-tertiary-container">
        {t('modules.addDialog.addressHelp')}
      </HelpLink>
    </section>
  );
}

/**
 * The visible reason below a button that waits for the tick; the button
 * names it with aria-describedby.
 */
export function AddressConsentWaiting({ id }: { id: string }) {
  const { t } = useTranslation();
  return (
    <p id={id} className="text-body-medium text-on-surface-variant" data-address-consent-waiting="">
      {t('modules.addDialog.addressConsentNeeded')}
    </p>
  );
}
