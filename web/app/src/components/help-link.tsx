import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { CircleHelp } from 'lucide-react';

const linkClass =
  'rounded-small text-primary underline underline-offset-4 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring';

/** A link to a help page (helpHref), opening in a new tab. */
export function HelpLink({ href, children }: { href: string; children: ReactNode }) {
  const { t } = useTranslation();
  return (
    <p className="text-body-medium">
      <a href={href} target="_blank" rel="noopener noreferrer" className={linkClass}>
        <CircleHelp aria-hidden="true" className="mr-1 inline size-4 align-text-bottom" />
        {children}
        <span className="sr-only">{` (${t('help.newTab')})`}</span>
      </a>
    </p>
  );
}
