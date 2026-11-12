import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { CircleHelp } from 'lucide-react';
import { cn } from '@vereinos/ui/lib/utils';

const linkClass =
  'rounded-small text-primary underline underline-offset-4 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring';

/**
 * A link to a help page (helpHref), opening in a new tab. className
 * changes the link, e.g. its colour on a container that is not a surface.
 */
export function HelpLink({ href, children, className }: { href: string; children: ReactNode; className?: string }) {
  const { t } = useTranslation();
  return (
    <p className="text-body-medium">
      <a href={href} target="_blank" rel="noopener noreferrer" className={cn(linkClass, className)}>
        <CircleHelp aria-hidden="true" className="mr-1 inline size-4 align-text-bottom" />
        {children}
        <span className="sr-only">{` (${t('help.newTab')})`}</span>
      </a>
    </p>
  );
}
