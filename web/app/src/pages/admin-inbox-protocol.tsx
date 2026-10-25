import { useParams, Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Download } from 'lucide-react';
import { Button, buttonVariants } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { Forbidden } from '@/components/forbidden';
import { PageHeading } from '@/components/page-heading';
import { wrapButtonClass } from '@/components/wrap-button';
import { documentFileUrl, getProtocol, INBOX_ADMIN_PATH, type AdminDelivery } from '@/lib/inbox-admin';
import { formatDate } from '@/lib/members';
import { inLang } from '@/lib/notifications';
import { LoadError, useLoad, useMemberName, useSourceLabel } from './admin-inbox';

/**
 * The protocol of a document (/verwaltung/postfach/<id>): title, date,
 * retention and checksum, then per recipient the way and the five steps
 * delivered, hint, opened, on the print list and sent by post; "–" where a
 * step did not happen.
 */
export function AdminInboxProtocolPage() {
  const { t, i18n } = useTranslation();
  const { id = '' } = useParams();
  const source = useSourceLabel();
  const [protocol, retry] = useLoad((signal) => getProtocol(id, signal), [id]);

  if (protocol.state === 'forbidden') return <Forbidden />;
  const time = new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium', timeStyle: 'short' });

  return (
    <div className="flex max-w-3xl flex-col gap-6">
      <PageHeading>{t('inboxAdmin.protocol.title')}</PageHeading>

      {protocol.state === 'loading' && (
        <p role="status" className="text-body-large">
          {t('inboxAdmin.protocol.loading')}
        </p>
      )}
      {protocol.state === 'error' && <LoadError text={t('inboxAdmin.protocol.loadError')} onRetry={retry} />}

      {protocol.state === 'ready' && (
        <>
          <section aria-labelledby="protocol-doc" className="flex flex-col items-start gap-2 rounded-large bg-surface-container-low p-4">
            <h2 id="protocol-doc" className="text-title-large wrap-anywhere">
              {inLang(protocol.value.document.title, i18n.language)}
            </h2>
            <p className="text-body-large">
              {t('inboxAdmin.protocol.delivered', { date: time.format(protocol.value.document.createdAt) })}
            </p>
            <p className="text-body-large">{t('inboxAdmin.protocol.from', { source: source(protocol.value.document.source) })}</p>
            {protocol.value.document.retainUntil && (
              <p className="text-body-large">
                {t('inboxAdmin.protocol.retainUntil', { date: formatDate(protocol.value.document.retainUntil, i18n.language) })}
              </p>
            )}
            <details className="max-w-full text-body-medium">
              <summary className="min-h-12 cursor-pointer content-center rounded-small text-label-large focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring">
                {t('inboxAdmin.protocol.checksum')}
              </summary>
              <p className="font-mono break-all">{protocol.value.document.sha256}</p>
            </details>
            <a
              href={documentFileUrl(protocol.value.document.id)}
              download={protocol.value.document.filename}
              className={cn(buttonVariants({ variant: 'outline' }), wrapButtonClass)}
            >
              <Download aria-hidden="true" className="size-5" />
              {t('inboxAdmin.protocol.download')}
            </a>
          </section>

          <section aria-labelledby="protocol-recipients" className="flex flex-col gap-3">
            <h2 id="protocol-recipients" className="text-title-large">
              {t('inboxAdmin.protocol.recipients', { count: protocol.value.deliveries.length })}
            </h2>
            {protocol.value.deliveries.length === 0 ? (
              <p className="text-body-large text-on-surface-variant">{t('inboxAdmin.protocol.none')}</p>
            ) : (
              <ul className="flex flex-col gap-2">
                {protocol.value.deliveries.map((d) => (
                  <li key={d.id}>
                    <RecipientCard delivery={d} format={(at) => time.format(at)} />
                  </li>
                ))}
              </ul>
            )}
          </section>
        </>
      )}

      <Button asChild variant="ghost" className={cn('self-start', wrapButtonClass)}>
        <Link to={INBOX_ADMIN_PATH}>{t('inboxAdmin.back')}</Link>
      </Button>
    </div>
  );
}

function RecipientCard({ delivery: d, format }: { delivery: AdminDelivery; format: (at: Date) => string }) {
  const { t } = useTranslation();
  const name = useMemberName();
  const steps: [string, Date | undefined][] = [
    ['delivered', d.deliveredAt],
    ['hint', d.hintAt],
    ['opened', d.openedAt],
    ['listed', d.listedAt],
    ['postal', d.postalAt],
  ];
  return (
    <article data-delivery={d.id} className="flex flex-col gap-2 rounded-medium bg-surface-container p-4">
      <h3 className="text-title-medium wrap-anywhere">{name(d)}</h3>
      <p className="text-body-medium text-on-surface-variant">
        {d.way === 'digital' ? t('inboxAdmin.protocol.wayDigital') : t(`inboxAdmin.protocol.wayPrint.${d.reason ?? 'no_account'}`)}
      </p>
      <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-body-medium">
        {steps.map(([key, at]) => (
          <div key={key} className="contents" data-step={key}>
            <dt className="text-on-surface-variant">{t(`inboxAdmin.protocol.step.${key}`)}</dt>
            <dd>{at ? <time dateTime={at.toISOString()}>{format(at)}</time> : t('inboxAdmin.protocol.missing')}</dd>
          </div>
        ))}
      </dl>
    </article>
  );
}
