import type { ComponentProps, ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { deskText, type Desk, type DeskItem } from '@/lib/desk';
import { DeskSection } from './desk-section';

// At least 48 px high: a touch target on the phone, also for a short title.
const linkClass =
  'inline-flex min-h-12 items-center rounded-small text-title-medium text-primary underline-offset-4 wrap-anywhere hover:underline focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring';

/** A core path stays in the app; an absolute URL is a plain link. */
export function DeskLink({ href, children, ...rest }: ComponentProps<'a'> & { href: string }) {
  return href.startsWith('/') ? (
    <Link to={href} {...rest}>
      {children}
    </Link>
  ) : (
    <a href={href} {...rest}>
      {children}
    </a>
  );
}

/**
 * Today or New. Without a source the section says that it comes soon;
 * with a source but no entry, that nothing is due.
 */
export function DeskItems({ section, desk }: { section: 'today' | 'new'; desk: Desk }) {
  const { t, i18n } = useTranslation();
  const items = desk.sections[section];
  const active = desk.active.includes(section);
  const time = new Intl.DateTimeFormat(i18n.language, section === 'today' ? { timeStyle: 'short' } : { dateStyle: 'medium', timeStyle: 'short' });
  const tr = (k: string) => t(k);

  let body: ReactNode;
  if (!active) {
    body = <p className="text-body-large text-on-surface-variant">{t(`desk.${section}.soon`)}</p>;
  } else if (items.length === 0) {
    body = <p className="text-body-large text-on-surface-variant">{t(`desk.${section}.empty`)}</p>;
  } else {
    body = (
      <ul className="flex flex-col gap-3">
        {items.map((item: DeskItem) => (
          <li key={`${item.source}/${item.id}`} className="flex flex-col gap-1">
            <div className="flex flex-wrap items-center gap-x-3">
              {item.at && (
                <time dateTime={item.at.toISOString()} className="text-label-large text-on-surface-variant">
                  {time.format(item.at)}
                </time>
              )}
              <DeskLink href={item.url} className={linkClass}>
                {deskText(item.title, i18n.language, tr)}
              </DeskLink>
              {item.count !== undefined && (
                <span className="rounded-full bg-secondary-container px-2 text-label-medium text-on-secondary-container">{item.count}</span>
              )}
            </div>
            {item.text && <p className="text-body-medium text-on-surface-variant wrap-anywhere">{deskText(item.text, i18n.language, tr)}</p>}
          </li>
        ))}
      </ul>
    );
  }
  return (
    <DeskSection id={`desk-${section}`} title={t(`desk.${section}.title`)} unavailable={desk.unavailableSections.includes(section)}>
      {body}
    </DeskSection>
  );
}
