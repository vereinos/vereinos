import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Download, Printer, TriangleAlert } from 'lucide-react';
import { Button, buttonVariants } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { Forbidden } from '@/components/forbidden';
import { HelpLink } from '@/components/help-link';
import { PageHeading } from '@/components/page-heading';
import { wrapButtonClass } from '@/components/wrap-button';
import { helpHref } from '@/lib/help';
import { MODULES_PATH } from '@/lib/modules';
import {
  downloadUrl,
  getRegister,
  recordsLang,
  type ModulePart,
  type ProcessingRecord,
  type RecordsLang,
  type RecordText,
} from '@/lib/records';
import { LoadError, useLoad } from './admin-inbox';

/**
 * The record of processing activities (/verwaltung/verarbeitungsverzeichnis):
 * the processings of the core and of every installed module in the language
 * of the page, the measures of the core, and print and download. Modules
 * whose part is missing are named at the top. A view only, no wizard.
 */
export function AdminRecordsPage() {
  const { t, i18n } = useTranslation();
  const lang = recordsLang(i18n.language);
  const [register, reload] = useLoad((signal) => getRegister(lang, signal), [lang]);

  if (register.state === 'forbidden') return <Forbidden />;
  // dateStyle cannot name the zone; the downloads are in UTC, the page in local time.
  const time = new Intl.DateTimeFormat(i18n.language, {
    year: 'numeric',
    month: 'long',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
    timeZoneName: 'short',
  });
  const missing = register.state === 'ready' ? register.value.modules.filter((m) => m.status !== 'ok') : [];

  return (
    <div className="flex max-w-3xl flex-col gap-6" data-print-records="">
      <header className="flex flex-col gap-2">
        <PageHeading>{t('records.title')}</PageHeading>
        <p className="text-body-large text-on-surface-variant print:hidden">{t('records.intro')}</p>
      </header>

      <div className="flex flex-wrap gap-2 print:hidden">
        <Button variant="outline" className={wrapButtonClass} onClick={() => window.print()}>
          <Printer aria-hidden="true" />
          {t('records.print')}
        </Button>
        <a href={downloadUrl('md', lang)} download className={cn(buttonVariants({ variant: 'outline' }), wrapButtonClass)}>
          <Download aria-hidden="true" />
          {t('records.downloadMarkdown')}
        </a>
        <a href={downloadUrl('json', lang)} download className={cn(buttonVariants({ variant: 'outline' }), wrapButtonClass)}>
          <Download aria-hidden="true" />
          {t('records.downloadJson')}
        </a>
      </div>

      {register.state === 'loading' && (
        <p role="status" className="text-body-large">
          {t('records.loading')}
        </p>
      )}
      {register.state === 'error' && <LoadError text={t('records.loadError')} onRetry={reload} />}

      {register.state === 'ready' && (
        <>
          <section aria-labelledby="records-controller" className="flex flex-col gap-3">
            <h2 id="records-controller" className="text-title-large">
              {t('records.controller.title')}
            </h2>
            <dl className="grid grid-cols-1 gap-x-4 gap-y-1 text-body-large medium:grid-cols-[auto_1fr]">
              <dt className="font-medium">{t('records.controller.club')}</dt>
              <dd className="wrap-anywhere" data-club="">
                {register.value.clubName}
              </dd>
              <dt className="font-medium">{t('records.controller.generated')}</dt>
              <dd>
                <time dateTime={register.value.generatedAt.toISOString()}>{time.format(register.value.generatedAt)}</time>
              </dd>
              {(['address', 'representation', 'dpo'] as const).map((k) => (
                <BlankLine key={k} label={t(`records.controller.${k}`)} />
              ))}
            </dl>
            <p role="note" className="rounded-medium bg-tertiary-container p-3 text-body-medium text-on-tertiary-container print:hidden">
              <span className="font-medium">{t('records.controller.fillTitle')}</span> {t('records.controller.fillText')}
            </p>
          </section>

          {missing.length > 0 && (
            <section
              aria-labelledby="records-missing"
              data-missing=""
              className="flex flex-col gap-2 rounded-medium bg-error-container p-4 text-on-error-container"
            >
              <h2 id="records-missing" className="flex items-center gap-2 text-title-medium">
                <TriangleAlert aria-hidden="true" className="size-5 shrink-0" />
                {t('records.missing.title', { count: missing.length })}
              </h2>
              <ul className="list-disc ps-6 text-body-medium">
                {missing.map((m) => (
                  <li key={m.id} className="wrap-anywhere">
                    {t('records.missing.item', { name: m.name, status: t(`records.status.${m.status}`) })}
                  </li>
                ))}
              </ul>
              <p className="text-body-medium print:hidden">
                {t('records.missing.hint')}{' '}
                <Link to={MODULES_PATH} className="underline">
                  {t('records.missing.toModules')}
                </Link>{' '}
                <a href={helpHref('verarbeitungsverzeichnis', 'fehlende-module')} target="_blank" rel="noopener noreferrer" className="underline">
                  {t('records.missing.help')}
                  <span className="sr-only">{` (${t('help.newTab')})`}</span>
                </a>
              </p>
            </section>
          )}

          <RecordsSection id="records-core" title={t('records.core')} records={register.value.core} lang={lang} />
          {register.value.modules.map((m) => (
            <ModuleSection key={m.id} part={m} lang={lang} />
          ))}

          <section aria-labelledby="records-toms" className="flex flex-col gap-3">
            <h2 id="records-toms" className="text-title-large">
              {t('records.toms.title')}
            </h2>
            <p className="text-body-medium text-on-surface-variant">{t('records.toms.intro')}</p>
            <ul className="flex list-disc flex-col gap-2 ps-6 text-body-large">
              {register.value.toms.map((tom) => (
                <li key={tom.de}>{tom[lang]}</li>
              ))}
            </ul>
            <p className="text-body-medium print:hidden">
              <HelpLink href={helpHref('verarbeitungsverzeichnis')}>{t('records.toms.help')}</HelpLink>
            </p>
          </section>
        </>
      )}
    </div>
  );
}

/** A line of the controller the club fills in by hand: only on paper. */
function BlankLine({ label }: { label: string }) {
  return (
    <div className="hidden print:contents" data-blank="">
      <dt className="font-medium">{label}</dt>
      <dd className="min-h-8 border-b border-outline" />
    </div>
  );
}

function ModuleSection({ part, lang }: { part: ModulePart; lang: RecordsLang }) {
  const { t } = useTranslation();
  const id = `records-module-${part.id}`;
  if (part.status === 'ok') return <RecordsSection id={id} title={part.name} records={part.records} lang={lang} module={part.id} />;
  return (
    <section aria-labelledby={id} data-module={part.id} className="flex flex-col gap-2">
      <h2 id={id} className="text-title-large wrap-anywhere">
        {part.name}
      </h2>
      <p className="text-body-large text-error">{t('records.partMissing', { status: t(`records.status.${part.status}`) })}</p>
    </section>
  );
}

function RecordsSection({
  id,
  title,
  records,
  lang,
  module,
}: {
  id: string;
  title: string;
  records: ProcessingRecord[];
  lang: RecordsLang;
  module?: string;
}) {
  const { t } = useTranslation();
  return (
    <section aria-labelledby={id} data-module={module ?? 'core'} className="flex flex-col gap-3">
      <h2 id={id} className="text-title-large wrap-anywhere">
        {title}
      </h2>
      {records.length === 0 ? (
        <p className="text-body-large text-on-surface-variant">{t('records.none')}</p>
      ) : (
        <ul className="flex flex-col gap-3">
          {records.map((r) => (
            <li key={r.id}>
              <RecordCard record={r} lang={lang} />
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

function RecordCard({ record: r, lang }: { record: ProcessingRecord; lang: RecordsLang }) {
  const { t } = useTranslation();
  const rows: [string, RecordText][] = [
    ['purpose', r.purpose],
    ['dataSubjects', r.dataSubjects],
    ['dataCategories', r.dataCategories],
    ['legalBasis', r.legalBasis],
    ['recipients', r.recipients],
    ['retention', r.retention],
  ];
  return (
    <article data-record={r.id} className="flex flex-col gap-2 rounded-medium bg-surface-container p-4 break-inside-avoid">
      <h3 className="font-mono text-title-medium wrap-anywhere">{r.id}</h3>
      <dl className="flex flex-col gap-2 text-body-medium">
        {rows.map(([key, value]) => (
          <div key={key} className="flex flex-col">
            <dt className="text-label-large text-on-surface-variant">{t(`records.field.${key}`)}</dt>
            <dd className="wrap-anywhere">{value[lang]}</dd>
          </div>
        ))}
        <div className="flex flex-col">
          <dt className="text-label-large text-on-surface-variant">{t('records.field.storage')}</dt>
          <dd className="font-mono wrap-anywhere">{r.storage}</dd>
        </div>
      </dl>
    </article>
  );
}
