import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { cn } from '@vereinos/ui/lib/utils';

interface DeskSectionProps {
  /** Unique within the page; the heading gets `${id}-title`. */
  id: string;
  title: string;
  /** A source of this section did not answer: a calm hint, no alarm. */
  unavailable?: boolean;
  /** Next to the heading, e.g. "Customize tiles". */
  action?: ReactNode;
  className?: string;
  children: ReactNode;
}

/** One section of the desk: a surface with an h2 heading. */
export function DeskSection({ id, title, unavailable, action, className, children }: DeskSectionProps) {
  const { t } = useTranslation();
  return (
    <section
      aria-labelledby={`${id}-title`}
      className={cn('flex min-w-0 flex-col gap-3 rounded-large bg-surface-container-low p-4', className)}
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id={`${id}-title`} className="text-title-large">
          {title}
        </h2>
        {action}
      </div>
      {children}
      {unavailable && <p className="text-body-medium text-on-surface-variant">{t('desk.unavailable')}</p>}
    </section>
  );
}
