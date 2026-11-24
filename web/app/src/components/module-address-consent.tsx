import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { cn } from '@vereinos/ui/lib/utils';

/**
 * The box below the rights of a module that wants to read postal
 * addresses of members: what that means and the tick the person must set
 * before "Install" or "Update" goes. id names the box, so the button can
 * point to it while it waits.
 */
export function AddressConsentBox({
  id,
  checked,
  onChange,
}: {
  id: string;
  checked: boolean;
  onChange: (on: boolean) => void;
}) {
  const { t } = useTranslation();
  const textId = useId();
  return (
    <section
      id={id}
      className="flex flex-col gap-2 rounded-medium bg-tertiary-container p-3 text-on-tertiary-container"
      data-address-consent=""
    >
      <p id={textId} className="text-body-medium">
        {t('modules.permissions.core_register_address')}
      </p>
      <label
        className={cn(
          'flex min-h-12 cursor-pointer items-start gap-3 text-body-large',
          'has-focus-visible:outline-3 has-focus-visible:outline-solid has-focus-visible:outline-ring',
        )}
      >
        <input
          type="checkbox"
          checked={checked}
          required
          aria-describedby={textId}
          onChange={(e) => onChange(e.target.checked)}
          className="mt-1 size-5 shrink-0 accent-primary"
          data-address-consent-check=""
        />
        <span>{t('modules.addDialog.addressConsent')}</span>
      </label>
    </section>
  );
}
