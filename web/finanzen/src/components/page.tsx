import { CircleHelp } from 'lucide-react';
import { type ReactNode, useEffect, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import { useLocation } from 'react-router';
import { cn } from '@vereinos/ui/lib/utils';
import { useMe } from '@/api/hooks';
import { useTitle } from '@/lib/title';
import { coreOrigin } from '@/lib/topbar';

/**
 * The help page of the core for this page (docs/hilfe/<lang>/finanzen.md),
 * in a new tab. href is the path at the core,
 * "/hilfe/<page>#<section>";
 * docs/hilfe/hilfe_test.go checks that the section exists. With iconOnly
 * only the icon shows and the label is for screen readers. A link is
 * dead on paper, so it never prints.
 */
export function HelpLink({
  href,
  label,
  ariaLabel,
  className,
  iconOnly,
}: {
  href: string;
  label?: string;
  ariaLabel?: string;
  className?: string;
  iconOnly?: boolean;
}) {
  const { t } = useTranslation();
  const me = useMe();
  const core = me.data ? coreOrigin(me.data.coreUrl) : null;
  if (!core) return null;
  return (
    <a
      href={`${core}${href}`}
      target="_blank"
      rel="noopener noreferrer"
      aria-label={ariaLabel}
      className={cn(
        'text-primary text-label-large inline-flex min-h-12 print:hidden items-center gap-2 rounded-full underline-offset-4 hover:underline focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-ring',
        iconOnly ? 'min-w-12 justify-center' : 'px-3',
        className,
      )}
    >
      <CircleHelp aria-hidden="true" className="size-5" />
      {iconOnly ? <span className="sr-only">{label ?? t('help.link')}</span> : (label ?? t('help.link'))}
    </a>
  );
}

/**
 * Heading of a page with an optional subtitle, a help link and buttons.
 * With helpLabel the help is an icon right of the title, so on a phone it
 * never stands alone in a line.
 */
export function PageHeader({
  title,
  subtitle,
  help,
  helpLabel,
  actions,
}: {
  title: string;
  subtitle?: ReactNode;
  help?: string;
  helpLabel?: string;
  actions?: ReactNode;
}) {
  useTitle(title);
  // After a move within the app the focus goes to the heading of the new
  // page, so a screen reader starts there; not on the first load.
  const { key } = useLocation();
  const heading = useRef<HTMLHeadingElement>(null);
  const first = useRef(key === 'default');
  useEffect(() => {
    if (!first.current) heading.current?.focus();
  }, []);
  return (
    <header className="flex flex-col gap-2">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex min-w-0 flex-col gap-1">
          <div className="flex min-w-0 flex-nowrap items-start gap-1">
            <h1 ref={heading} tabIndex={-1} className="text-headline-small min-w-0 break-words outline-none">
              {title}
            </h1>
            {help && helpLabel && <HelpLink href={help} iconOnly label={helpLabel} className="-my-2 shrink-0" />}
          </div>
          {subtitle && <div className="text-body-medium text-on-surface-variant">{subtitle}</div>}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {help && !helpLabel && <HelpLink href={help} />}
          {actions}
        </div>
      </div>
    </header>
  );
}
