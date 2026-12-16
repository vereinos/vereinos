import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Alert, AlertDescription, AlertTitle } from '@vereinos/ui/components/alert';
import { Input } from '@vereinos/ui/components/input';
import type { ImportDraft } from '@/lib/import-draft';
import { counts, IMPORT_HELP } from '@/lib/import';
import { formatCents, formatSigned } from '@/lib/money';
import { amountKeyboard } from '@/lib/setup';
import type { Account, ImportAccount, ImportPreview, ImportRowError } from '@/types';
import { Field } from './field';
import type { Change } from './import-steps';
import { HelpLink } from './page';

/**
 * Step 6: per account the opening balance, the entries already booked
 * in the year, income and expense of the import, the balance after it,
 * the end balance of the Excel and the difference. Required for every
 * account of the rows; for a counter account it may stay empty. A
 * missing opening balance points to the accounts page.
 */
export function BalancesStep({
  draft,
  change,
  year,
  rows,
  errors,
  accounts,
  fieldError,
}: {
  draft: ImportDraft;
  change: Change;
  year: number;
  rows: ImportAccount[];
  errors: ImportRowError[];
  accounts: ReadonlyMap<string, Account>;
  /** The i18n key of what is wrong with the field of an account, if anything. */
  fieldError: (accountId: string) => string | undefined;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const ends = new Map(draft.ends);
  const set = (id: string, text: string) => change((d) => ({ ...d, ends: [...d.ends.filter(([a]) => a !== id), [id, text]] }));
  return (
    <>
      <p className="text-body-medium">{t('import.balances.text')}</p>
      <ul className="flex max-w-2xl flex-col gap-3">
        {rows.map((r) => {
          const a = accounts.get(r.account_id);
          const name = a ? t('ledger.accountChip', { code: a.code, name: a.name }) : r.code;
          const openingMissing = errors.some((e) => e.account_id === r.account_id && e.code === 'opening_missing');
          const err = fieldError(r.account_id);
          return (
            <li key={r.account_id} className="border-outline-variant rounded-medium flex flex-col gap-2 border p-3" data-import-account={r.code}>
              <h3 className="text-title-medium wrap-anywhere">{name}</h3>
              <dl className="text-body-medium grid grid-cols-[1fr_auto] gap-x-4 gap-y-1">
                <dt>{t('import.balances.opening', { year })}</dt>
                <dd className="text-end">{r.opening_cents === null ? t('import.balances.openingNone') : formatSigned(r.opening_cents, lang)}</dd>
                <dt>{t('import.balances.existing', { count: r.existing_count })}</dt>
                <dd className="text-end">{formatSigned(r.existing_cents, lang)}</dd>
                <dt>{t('import.balances.in')}</dt>
                <dd className="text-end">{formatCents(r.import_in_cents, lang)}</dd>
                <dt>{t('import.balances.out')}</dt>
                <dd className="text-end">{formatSigned(-r.import_out_cents, lang)}</dd>
                <dt className="text-label-large">{t('import.balances.after')}</dt>
                <dd className="text-label-large text-end">{formatSigned(r.balance_after_cents, lang)}</dd>
              </dl>
              {openingMissing && (
                <Alert variant="destructive">
                  <AlertDescription className="flex flex-col items-start gap-1">
                    <span>{t('import.balances.openingMissing', { code: r.code, year })}</span>
                    <span>{t('import.balances.toAccountsKeeps')}</span>
                    <Link to="/accounts" className="text-primary text-label-large inline-flex min-h-12 items-center underline underline-offset-4">
                      {t('import.balances.toAccounts')}
                    </Link>
                  </AlertDescription>
                </Alert>
              )}
              <Field
                label={t(r.required ? 'import.balances.stated' : 'import.balances.statedOptional', { code: r.code })}
                hint={t(r.required ? 'import.balances.statedHint' : 'import.balances.optionalWhy')}
                error={err ? t(err) : undefined}
              >
                <Input
                  autoComplete="off"
                  className="max-w-48"
                  {...amountKeyboard(a?.kind ?? 'BANK')}
                  value={ends.get(r.account_id) ?? ''}
                  onChange={(e) => set(r.account_id, e.target.value)}
                />
              </Field>
              {r.difference_cents === 0 && (
                <p className="text-body-medium" data-import-difference={r.code}>
                  {t('import.balances.match')}
                </p>
              )}
              {r.difference_cents !== null && r.difference_cents !== 0 && (
                <div className="text-body-medium flex flex-col gap-1" data-import-difference={r.code}>
                  {/* difference_cents is the balance after minus the Excel. */}
                  <p className="text-error">
                    {t(r.difference_cents > 0 ? 'import.balances.differenceMore' : 'import.balances.differenceLess', {
                      amount: formatCents(Math.abs(r.difference_cents), lang),
                    })}
                  </p>
                  <p>{t('import.balances.checkTitle')}</p>
                  <ul className="list-disc ps-6">
                    {(['opening', 'booked', 'skipped', 'swapped'] as const).map((k) => (
                      <li key={k}>{t(`import.balances.check.${k}`)}</li>
                    ))}
                  </ul>
                </div>
              )}
            </li>
          );
        })}
      </ul>
      <HelpLink href={`${IMPORT_HELP}#endbestand`} label={t('import.help.balances')} className="-ms-3 self-start" />
    </>
  );
}

/** Step 7: what will be booked, the notice R16 and why the button may be locked. */
export function CommitStep({ preview, year, fileName, blocked }: { preview: ImportPreview; year: number; fileName: string; blocked: string | null }) {
  const { t } = useTranslation();
  const n = counts(preview);
  return (
    <>
      <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1">
        <dt className="text-on-surface-variant">{t('import.commit.year')}</dt>
        <dd>{year}</dd>
        <dt className="text-on-surface-variant">{t('import.commit.file')}</dt>
        <dd className="wrap-anywhere">
          <bdi>{fileName}</bdi>
        </dd>
        <dt className="text-on-surface-variant">{t('import.preview.entries')}</dt>
        <dd>{t('import.preview.entriesValue', { count: n.entries, transfers: n.transfers })}</dd>
        <dt className="text-on-surface-variant">{t('import.preview.skippedLabel')}</dt>
        <dd>{n.skipped}</dd>
      </dl>
      <Alert className="flex-col" data-import-notice="r16">
        <AlertTitle>{t('import.commit.noticeTitle')}</AlertTitle>
        <AlertDescription className="flex flex-col gap-1">
          <span>{t('import.commit.notice', { year })}</span>
          <span>{t('import.commit.noticeWhat')}</span>
        </AlertDescription>
      </Alert>
      <HelpLink href={`${IMPORT_HELP}#aufbewahren`} label={t('import.help.keep')} className="-ms-3 self-start" />
      <Alert className="flex-col" data-import-final="">
        <AlertTitle>{t('import.commit.finalTitle')}</AlertTitle>
        <AlertDescription className="flex flex-col items-start gap-1">
          <span>{t('import.commit.final')}</span>
          <HelpLink href={`${IMPORT_HELP}#korrigieren`} label={t('import.help.correct')} className="-ms-3" />
        </AlertDescription>
      </Alert>
      {blocked && (
        <p className="text-body-medium text-error" role="status">
          {blocked}
        </p>
      )}
    </>
  );
}
