import type { ReactNode, Ref } from 'react';
import { useTranslation } from 'react-i18next';
import { cn } from '@vereinos/ui/lib/utils';

/**
 * "Details ▸", folded at first: the technical IDs of rights and roles, for
 * those who want them. IDs never stand as the main text.
 */
export function IdDetails({
  children,
  className,
  ref,
  ...data
}: {
  children: ReactNode;
  className?: string;
  ref?: Ref<HTMLDetailsElement>;
} & { [data: `data-${string}`]: string }) {
  const { t } = useTranslation();
  return (
    <details ref={ref} className={cn('flex flex-col gap-2 text-body-medium', className)} {...data}>
      <summary className="min-h-12 cursor-pointer content-center text-label-large text-primary">{t('modules.catalog.details')}</summary>
      <div className="flex flex-col gap-2 pt-1">{children}</div>
    </details>
  );
}

/** The IDs as a list in small monospace. */
export function IdList({ ids, ...data }: { ids: readonly string[] } & { [data: `data-${string}`]: string }) {
  return (
    <ul className="flex flex-col gap-1" {...data}>
      {ids.map((id) => (
        <li key={id}>
          <code translate="no" className="font-mono text-body-small wrap-anywhere">
            {id}
          </code>
        </li>
      ))}
    </ul>
  );
}
