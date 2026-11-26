import { ChevronDown } from 'lucide-react';
import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { cn } from '@vereinos/ui/lib/utils';
import { type Area, AREAS } from '@/types';

/**
 * The area of a line as a chip that is always shown ("Bereich: ideeller
 * Bereich ▾"): a native <select>, so keyboard, screen reader and the
 * picker of the phone work. Empty until a suggestion or a choice fills it;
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
          'border-outline text-on-surface relative inline-flex min-h-12 w-fit max-w-full items-center gap-1 rounded-small border ps-3 pe-9 focus-within:outline-2 focus-within:outline-primary',
          value ? 'bg-secondary-container text-on-secondary-container border-transparent' : '',
          error ? 'border-error' : '',
        )}
      >
        <label htmlFor={id} className="text-label-large shrink-0">
          {t('area.chip')}
          {suffix && <span className="sr-only">{suffix}</span>}
        </label>
        <select
          id={id}
          value={value}
          onChange={(e) => onChange(e.target.value as Area)}
          aria-invalid={error ? true : undefined}
          aria-describedby={error ? `${id}-error` : undefined}
          className="text-label-large min-h-12 min-w-0 cursor-pointer appearance-none truncate bg-transparent outline-none"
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
        <ChevronDown aria-hidden="true" className="pointer-events-none absolute end-2 size-5" />
      </div>
      {error && (
        <p id={`${id}-error`} className="text-body-small text-error">
          {error}
        </p>
      )}
    </div>
  );
}
