import { useState, type ReactNode } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Download, Info, Pencil, Plus, Printer, TriangleAlert } from 'lucide-react';
import { Button, buttonVariants } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { ControllerDialog } from '@/components/controller-dialog';
import { Forbidden } from '@/components/forbidden';
import { HelpLink } from '@/components/help-link';
import { PageHeading } from '@/components/page-heading';
import { wrapButtonClass } from '@/components/wrap-button';
import { CLUB_PATH } from '@/lib/admin';
import { helpHref } from '@/lib/help';
import { MODULES_PATH } from '@/lib/modules';
import {
  downloadUrl,
  getRegister,
  missingOf,
  recordsLang,
  RECIPIENT_CATEGORIES,
  SAFEGUARDS,
  type ControllerDetails,
  type ModulePart,
  type ProcessingRecord,
  type RecordsLang,
  type RecordText,
  type Transfer,
} from '@/lib/records';
import { LoadError, useLoad } from './admin-inbox';

/**
 * The record of processing activities (/verwaltung/verarbeitungsverzeichnis):
 * the processings of the core and of every installed module in the language
 * of the page, the measures of the core, and print and download. Modules
 * whose part is missing are named at the top. The details of the
 * controller in the head are kept in a dialog, opened only on request; no
 * wizard.
 */
export function AdminRecordsPage() {
  const { t, i18n } = useTranslation();
  const lang = recordsLang(i18n.language);
  const [register, reload, setRegister] = useLoad((signal) => getRegister(lang, signal), [lang]);
  const [editing, setEditing] = useState(false);

  // The saved details show at once; the register is then fetched anew
  // in the background, without unmounting the page (the focus stays).
  function saved(details: ControllerDetails) {
    setEditing(false);
    if (register.state !== 'ready') return;
    setRegister({ ...register.value, controller: details, missing: missingOf(register.value.clubName, details) });
    getRegister(lang).then(setRegister, () => {
      // Keeps what was just saved; the next visit loads anew.
    });
  }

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
              <Detail label={t('records.controller.club')} value={register.value.clubName} name="club" />
              <dt className="font-medium">{t('records.controller.generated')}</dt>
              <dd>
                <time dateTime={register.value.generatedAt.toISOString()}>{time.format(register.value.generatedAt)}</time>
              </dd>
              <Detail label={t('records.controller.address')} value={register.value.controller.address} name="address" />
              <Detail label={t('records.controller.representation')} value={register.value.controller.representation} name="representation" />
              <Detail label={t('records.controller.contact')} value={register.value.controller.contact} name="contact" />
              <Detail
                label={t('records.controller.dpo')}
                value={
                  register.value.controller.dpoAppointed === null
                    ? ''
                    : register.value.controller.dpoAppointed
                      ? register.value.controller.dpoContact
                      : t('records.controller.noDpo')
                }
                name="dpo"
              />
            </dl>
            <div className="flex flex-col items-start gap-3 print:hidden">
              {register.value.missing.length > 0 && (
                <div role="note" data-controller-missing="" className="self-stretch rounded-medium bg-tertiary-container p-3 text-body-medium text-on-tertiary-container">
                  <p className="font-medium">{t('records.controller.missingTitle')}</p>
                  <ul className="list-disc ps-6">
                    {register.value.missing.map((k) => (
                      <li key={k}>{t(`records.controller.missingKey.${k}`)}</li>
                    ))}
                  </ul>
                  <p>
                    {t('records.controller.missingText')}
                    {register.value.missing.includes('club_name') && (
                      <>
                        {' '}
                        <Link to={CLUB_PATH} className="underline">
                          {t('records.controller.toClub')}
                        </Link>
                      </>
                    )}
                  </p>
                </div>
              )}
              {/* One button in both states, so the focus can come back to it after saving. */}
              <Button variant="outline" className={wrapButtonClass} onClick={() => setEditing(true)}>
                {register.value.missing.length > 0 ? <Plus aria-hidden="true" /> : <Pencil aria-hidden="true" />}
                {t(register.value.missing.length > 0 ? 'records.controller.fill' : 'records.controller.edit')}
              </Button>
            </div>
            <ControllerDialog open={editing} initial={register.value.controller} onClose={() => setEditing(false)} onSaved={saved} />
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

/** A detail of the head: its value over as many lines as it has, else a blank line on paper. */
function Detail({ label, value, name }: { label: string; value: string; name: string }) {
  if (value.trim() === '') return <BlankLine label={label} name={name} />;
  return (
    <>
      <dt className="font-medium">{label}</dt>
      <dd className="whitespace-pre-line wrap-anywhere" data-detail={name}>
        {value}
      </dd>
    </>
  );
}

/** A line of the controller the club fills in by hand: only on paper. */
function BlankLine({ label, name }: { label: string; name: string }) {
  return (
    <div className="hidden print:contents" data-blank={name}>
      <dt className="font-medium">{label}</dt>
      <dd className="min-h-8 border-b border-outline" />
    </div>
  );
}

function ModuleSection({ part, lang }: { part: ModulePart; lang: RecordsLang }) {
  const { t } = useTranslation();
  const id = `records-module-${part.id}`;
  if (part.status === 'ok') {
    return (
      <RecordsSection
        id={id}
        title={part.name}
        records={part.records}
        lang={lang}
        module={part.id}
        note={
          part.contract === 'v1' && (
            <p
              role="note"
              data-records-v1=""
              className="flex gap-2 rounded-medium bg-surface-container-high p-3 text-body-medium text-on-surface-variant"
            >
              <Info aria-hidden="true" className="size-5 shrink-0" />
              <span>{t('records.v1Missing')}</span>
            </p>
          )
        }
      >
        {part.contract === 'v2' && <ModuleToms id={`${id}-toms`} toms={part.toms} lang={lang} />}
      </RecordsSection>
    );
  }
  return (
    <section aria-labelledby={id} data-module={part.id} className="flex flex-col gap-2">
      <h2 id={id} className="text-title-large wrap-anywhere">
        {part.name}
      </h2>
      <p className="text-body-large text-error">{t('records.partMissing', { status: t(`records.status.${part.status}`) })}</p>
    </section>
  );
}

/** The measures a module in v2 takes on top of the core's. */
function ModuleToms({ id, toms, lang }: { id: string; toms: RecordText[]; lang: RecordsLang }) {
  const { t } = useTranslation();
  return (
    <div aria-labelledby={id} role="group" data-module-toms="" className="flex flex-col gap-2 break-inside-avoid">
      <h3 id={id} className="text-title-medium">
        {t('records.moduleToms.title')}
      </h3>
      {toms.length === 0 ? (
        <p className="text-body-medium text-on-surface-variant">{t('records.moduleToms.none')}</p>
      ) : (
        <ul className="flex list-disc flex-col gap-1 ps-6 text-body-medium">
          {toms.map((tom, i) => (
            <li key={i} className="wrap-anywhere">
              {tom[lang]}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function RecordsSection({
  id,
  title,
  records,
  lang,
  module,
  note,
  children,
}: {
  id: string;
  title: string;
  records: ProcessingRecord[];
  lang: RecordsLang;
  module?: string;
  /** Shown under the heading. */
  note?: ReactNode;
  /** Shown after the records. */
  children?: ReactNode;
}) {
  const { t } = useTranslation();
  return (
    <section aria-labelledby={id} data-module={module ?? 'core'} className="flex flex-col gap-3">
      <h2 id={id} className="text-title-large wrap-anywhere">
        {title}
      </h2>
      {note}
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
      {children}
    </section>
  );
}

function RecordCard({ record: r, lang }: { record: ProcessingRecord; lang: RecordsLang }) {
  const { t } = useTranslation();
  const row = (key: string, value: RecordText) => (
    <div key={key} className="flex flex-col">
      <dt className="text-label-large text-on-surface-variant">{t(`records.field.${key}`)}</dt>
      <dd className="wrap-anywhere">{value[lang]}</dd>
    </div>
  );
  return (
    <article data-record={r.id} className="flex flex-col gap-2 rounded-medium bg-surface-container p-4 break-inside-avoid">
      <h3 className="font-mono text-title-medium wrap-anywhere">{r.id}</h3>
      <dl className="flex flex-col gap-2 text-body-medium">
        <div className="flex flex-col" data-purpose>
          <dt className="text-label-large text-on-surface-variant">{t('records.field.purpose')}</dt>
          <dd className="wrap-anywhere">
            {r.purpose[lang]}
            {r.purposeItems && (
              <ul className="mt-1 list-disc ps-6">
                {r.purposeItems.map((item, i) => (
                  <li key={i}>{item[lang]}</li>
                ))}
              </ul>
            )}
          </dd>
        </div>
        {row('dataSubjects', r.dataSubjects)}
        {row('dataCategories', r.dataCategories)}
        {row('legalBasis', r.legalBasis)}
        {row('recipients', r.recipients)}
        {r.recipientCategories && (
          <div className="flex flex-col" data-field="recipientCategories">
            <dt className="text-label-large text-on-surface-variant">{t('records.field.recipientCategories')}</dt>
            <dd className="wrap-anywhere">
              {r.recipientCategories.length === 0 ? (
                t('records.nothing')
              ) : (
                <ul className="list-disc ps-6">
                  {r.recipientCategories.map((c, i) => (
                    <li key={i}>{known(RECIPIENT_CATEGORIES, c) ? t(`records.category.${c}`) : c}</li>
                  ))}
                </ul>
              )}
            </dd>
          </div>
        )}
        {r.thirdCountryTransfers && (
          <div className="flex flex-col" data-field="transfers">
            <dt className="text-label-large text-on-surface-variant">{t('records.field.transfers')}</dt>
            <dd className="wrap-anywhere">
              {r.thirdCountryTransfers.length === 0
                ? t('records.nothing')
                : r.thirdCountryTransfers.map((tr, i) => <TransferDetails key={i} transfer={tr} lang={lang} />)}
            </dd>
          </div>
        )}
        {row('retention', r.retention)}
        <div className="flex flex-col">
          <dt className="text-label-large text-on-surface-variant">{t('records.field.storage')}</dt>
          <dd className="font-mono wrap-anywhere">{r.storage}</dd>
        </div>
      </dl>
    </article>
  );
}

function known<T extends string>(values: readonly T[], v: string): v is T {
  return (values as readonly string[]).includes(v);
}

/** The name of a country in the language of the page, else its code. */
function countryName(code: string, language: string): string {
  try {
    return new Intl.DisplayNames([language], { type: 'region', fallback: 'code' }).of(code) ?? code;
  } catch {
    return code;
  }
}

function TransferDetails({ transfer: tr, lang }: { transfer: Transfer; lang: RecordsLang }) {
  const { t, i18n } = useTranslation();
  const rows: [string, string][] = [
    ['country', countryName(tr.country, i18n.language)],
    ['recipient', tr.recipient[lang]],
    ['safeguard', known(SAFEGUARDS, tr.safeguard) ? t(`records.safeguard.${tr.safeguard}`) : tr.safeguard],
    ['details', tr.details[lang]],
  ];
  return (
    <dl data-transfer={tr.country} className="mt-1 grid grid-cols-1 gap-x-3 border-s-2 border-outline-variant ps-3 first:mt-0 medium:grid-cols-[auto_1fr]">
      {rows.map(([key, value]) => (
        <div key={key} className="contents">
          <dt className="font-medium">{t(`records.transfer.${key}`)}</dt>
          <dd className="wrap-anywhere">{value}</dd>
        </div>
      ))}
    </dl>
  );
}
