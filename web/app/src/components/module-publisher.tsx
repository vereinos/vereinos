import { useTranslation } from 'react-i18next';
import { ShieldAlert } from 'lucide-react';
import { cn } from '@vereinos/ui/lib/utils';
import { helpHref } from '@/lib/help';
import { PUBLISHER_VEREINOS } from '@/lib/modules';
import { HelpLink } from './help-link';

/** The name of publisher p for people: "VereinOS", or the short name of another publisher. */
export function usePublisherName(): (p: string) => string {
  const { t } = useTranslation();
  return (p) => (p === PUBLISHER_VEREINOS ? t('modules.publisher.vereinos') : p);
}

/**
 * "Publisher: …" of a module; for one not from VereinOS also the mark
 * "Not from VereinOS", with an icon, not only a colour. The mark is
 * tertiary on purpose: it labels a module that is already trusted, while
 * ThirdPartyWarning (error) asks for a decision before installing.
 */
export function PublisherInfo({ publisher, className }: { publisher: string; className?: string }) {
  const { t } = useTranslation();
  const name = usePublisherName()(publisher);
  return (
    <p
      className={cn('flex flex-wrap items-center gap-x-2 gap-y-1 text-body-medium text-on-surface-variant', className)}
      data-publisher={publisher}
    >
      <span className="wrap-anywhere">{t('modules.publisher.label', { name })}</span>{' '}
      {publisher !== PUBLISHER_VEREINOS && (
        <span
          className="inline-flex items-center gap-1 rounded-small bg-tertiary-container px-2 py-0.5 text-label-large text-on-tertiary-container"
          data-third-party=""
        >
          <ShieldAlert aria-hidden="true" className="size-4 shrink-0" />
          {t('modules.publisher.third')}
        </span>
      )}
    </p>
  );
}

/**
 * The warning before installing or updating a module not from VereinOS:
 * who publishes it, that VereinOS has not checked it, and the help. It
 * cannot be dismissed. short is the version of the update dialog.
 */
export function ThirdPartyWarning({ publisher, short = false }: { publisher: string; short?: boolean }) {
  const { t } = useTranslation();
  const name = usePublisherName()(publisher);
  if (publisher === PUBLISHER_VEREINOS) return null;
  return (
    <section
      aria-label={t('modules.publisher.third')}
      className="flex flex-col gap-2 rounded-medium bg-error-container p-4 text-on-error-container"
      data-third-party-warning=""
    >
      <p className="flex items-start gap-2 text-title-small">
        <ShieldAlert aria-hidden="true" className="size-5 shrink-0" />
        {t('modules.publisher.third')}
      </p>
      <p className="text-body-medium wrap-anywhere">
        {t(short ? 'modules.publisher.warningUpdate' : 'modules.publisher.warning', { name })}
      </p>
      <HelpLink href={helpHref('module-anbieter', 'nicht-von-vereinos')} className="text-on-error-container">
        {t('modules.publisher.help')}
      </HelpLink>
    </section>
  );
}
