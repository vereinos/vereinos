import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { CircleHelp } from 'lucide-react';
import { cn } from '@vereinos/ui/lib/utils';

const linkClass =
  'inline-flex min-h-12 items-center gap-1 rounded-small text-primary focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring';

/**
 * A link to a help page (helpHref), opening in a new tab, at least 48 px
 * high as a touch target. className changes the link, e.g. its colour on a
 * container that is not a surface.
 */
export function HelpLink({ href, children, className }: { href: string; children: ReactNode; className?: string }) {
  const { t } = useTranslation();
  return (
    <p className="text-body-medium">
      <a href={href} target="_blank" rel="noopener noreferrer" className={cn(linkClass, className)}>
        <CircleHelp aria-hidden="true" className="size-4 shrink-0" />
        <span className="underline underline-offset-4">
          {children}
          <span className="sr-only">{` (${t('help.newTab')})`}</span>
        </span>
      </a>
    </p>
  );
}
