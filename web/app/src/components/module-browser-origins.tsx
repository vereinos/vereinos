import { useId } from 'react';
import { useTranslation } from 'react-i18next';

/**
 * Origins the surface of a module loads from in the browser
 * (browser_origins), as plain text: the administration agrees to these
 * addresses, so it sees them as they are, never as links and never
 * translated. note adds what the addresses learn.
 */
export function OriginList({ label, list, data, note = false }: { label: string; list: string[]; data: string; note?: boolean }) {
  const { t } = useTranslation();
  const labelId = useId();
  return (
    <div className="flex flex-col gap-1">
      <p id={labelId} className="text-label-large">
        {label}
      </p>
      <ul className="list-disc ps-5" aria-labelledby={labelId} data-origins={data}>
        {list.map((o) => (
          <li key={o}>
            <code translate="no" className="font-mono wrap-anywhere">
              {o}
            </code>
          </li>
        ))}
      </ul>
      {note && (
        <p className="text-body-medium text-on-surface-variant" data-origins-privacy="">
          {t('modules.update.originsPrivacy')}
        </p>
      )}
    </div>
  );
}
