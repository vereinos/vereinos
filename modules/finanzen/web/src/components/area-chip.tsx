import { ChevronDown } from 'lucide-react';
import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { cn } from '@vereinos/ui/lib/utils';
import { type Area, AREAS, isArea } from '@/types';

/**
 * The area of a line as a chip that is always shown ("Bereich: ideeller
 * Bereich ▾"): a native <select>, so keyboard, screen reader and the
 * picker of the phone work. The select lies invisible over the chip and
 * the chip shows its value as text, so a long area name wraps at 360 px
 * instead of being cut off. Empty until a suggestion or a choice fills it;
 * then the error stands at the chip. suffix names the line when there are
 * several (only for screen readers, the card shows it).
 */
export function AreaChip({
  value,
  onChange,
  error,
  suffix,
}: {
  value: Area | '';
  onChange: (area: Area) => void;
  error?: string;
  suffix?: string;
}) {
  const { t } = useTranslation();
  const id = useId();
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <div
        className={cn(
          'border-outline text-on-surface relative flex min-h-12 w-full flex-wrap items-center gap-x-1 rounded-small border py-2 ps-3 pe-9 focus-within:outline-2 focus-within:outline-primary sm:w-fit sm:max-w-full',
          value ? 'bg-secondary-container text-on-secondary-container border-transparent' : '',
          error ? 'border-error' : '',
        )}
      >
        <label htmlFor={id} className="text-label-large">
          {t('area.chip')}
          {suffix && <span className="sr-only">{suffix}</span>}
        </label>
        <span aria-hidden="true" className="text-label-large min-w-0 break-words">
          {value ? t(`area.name.${value}`) : t('area.choose')}
        </span>
        <select
          id={id}
          value={value}
          onChange={(e) => {
            if (isArea(e.target.value)) onChange(e.target.value);
          }}
          aria-invalid={error ? true : undefined}
          aria-describedby={error ? `${id}-error` : undefined}
          className="text-label-large absolute -inset-px cursor-pointer appearance-none opacity-0"
        >
          <option value="" disabled>
            {t('area.choose')}
          </option>
          {AREAS.map((a) => (
            <option key={a} value={a}>
              {t(`area.name.${a}`)}
            </option>
          ))}
        </select>
        <ChevronDown aria-hidden="true" className="pointer-events-none absolute end-2 top-1/2 size-5 -translate-y-1/2" />
      </div>
      {error && (
        <p id={`${id}-error`} className="text-body-small text-error">
          {error}
        </p>
      )}
    </div>
  );
}
