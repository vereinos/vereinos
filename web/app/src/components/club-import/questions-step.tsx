import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { wrapButtonClass } from '@/components/wrap-button';
import {
  enableAnswered,
  FIELDS,
  isLastRow,
  questionsOf,
  type Answers,
  type ContactField,
  type DuplicateRow,
  type Preview,
  type Question,
  type QuestionKey,
  type RowAnswer,
} from '@/lib/club-import';
import { formatDate } from '@/lib/members';
import { optionClass } from './styles';

export const questionId = (key: QuestionKey) => `vos-import-question-${key}`;

/** One question. It takes the focus when it is new or lacks its answer. */
function Block({ name, title, missing, children }: { name: QuestionKey; title: string; missing: boolean; children: ReactNode }) {
  const { t } = useTranslation();
  const id = questionId(name);
  return (
    <section
      id={id}
      tabIndex={-1}
      aria-labelledby={`${id}-title`}
      aria-describedby={missing ? `${id}-error` : undefined}
      className="flex flex-col gap-3 rounded-large bg-surface-container-low p-4 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring"
      data-import-question={name}
    >
      <h2 id={`${id}-title`} className="text-title-medium">
        {title}
      </h2>
      {children}
      {missing && (
        <p id={`${id}-error`} className="text-body-small text-error">
          {t(`clubImport.questions.missing.${name}`)}
        </p>
      )}
    </section>
  );
}

function YesNo({
  name,
  value,
  missing,
  yes,
  no,
  onChange,
}: {
  name: QuestionKey;
  value: boolean | null;
  missing: boolean;
  yes: string;
  no: string;
  onChange: (value: boolean) => void;
}) {
  const id = questionId(name);
  return (
    <div
      role="radiogroup"
      aria-labelledby={`${id}-title`}
      aria-required="true"
      aria-invalid={missing || undefined}
      aria-describedby={missing ? `${id}-error` : undefined}
      className="flex flex-col"
    >
      {[true, false].map((v) => (
        <label key={String(v)} className={optionClass}>
          <input
            type="radio"
            name={id}
            value={v ? 'yes' : 'no'}
            checked={value === v}
            onChange={() => onChange(v)}
            className="size-5 shrink-0 accent-primary"
          />
          <span className="min-w-0 py-2 break-words">{v ? yes : no}</span>
        </label>
      ))}
    </div>
  );
}

function Examples({ question }: { question: Question }) {
  const { t } = useTranslation();
  if (question.examples.length === 0) return null;
  return (
    <div className="text-body-medium">
      <p>{t('clubImport.questions.examples')}</p>
      <ul className="list-disc pl-6" data-import-examples="">
        {question.examples.map((e, i) => (
          <li key={i} className="wrap-anywhere">
            {t('clubImport.questions.example', { from: e.from, to: e.to })}
          </li>
        ))}
      </ul>
    </div>
  );
}

/**
 * What the file leaves open, each asked once for all rows and without a
 * preselected answer: turning on details, a joining date, rows that are
 * the same person, leading zeros. staleDate says that the common date
 * changed since the core listed the duplicate rows.
 */
export function QuestionsStep({
  preview,
  answers,
  missing,
  canEnable,
  staleDate,
  onChange,
}: {
  preview: Preview;
  answers: Answers;
  missing: readonly QuestionKey[];
  canEnable: boolean;
  staleDate: boolean;
  onChange: (answers: Answers) => void;
}) {
  const { t } = useTranslation();
  const set = (next: Partial<Answers>) => onChange({ ...answers, ...next });
  const { joinedOn, postalCode, phone } = preview.questions;
  const keys = questionsOf(preview);
  const dateId = `${questionId('joined_on')}-date`;
  return (
    <>
      {keys.includes('enable') && (
        <Block
          name="enable"
          title={t(canEnable ? 'clubImport.questions.enable.title' : 'clubImport.questions.enable.titleForbidden')}
          missing={missing.includes('enable')}
        >
          <p className="text-body-medium">{t('clubImport.questions.enable.text')}</p>
          <ul className="flex flex-col gap-2 text-body-medium">
            {preview.disabled.map((f: ContactField) => (
              <li key={f}>
                <span className="block text-title-small">{t(`memberFields.label.${f}`)}</span>
                <span className="block text-on-surface-variant">{t(`memberFields.purpose.${f}`)}</span>
              </li>
            ))}
          </ul>
          <p className="text-body-medium text-on-surface-variant">{t('clubImport.questions.enable.retention')}</p>
          {canEnable ? (
            <>
              <YesNo
                name="enable"
                value={enableAnswered(preview, answers) ? answers.enable!.length > 0 : null}
                missing={missing.includes('enable')}
                yes={t('clubImport.questions.enable.yes')}
                no={t('clubImport.questions.enable.no')}
                onChange={(yes) => set({ enable: yes ? preview.disabled : [] })}
              />
              <p className="text-body-medium text-on-surface-variant">{t('clubImport.questions.enable.some')}</p>
            </>
          ) : (
            <p role="note" className="text-body-medium" data-import-enable-forbidden="">
              {t('clubImport.questions.enable.forbidden')}
            </p>
          )}
        </Block>
      )}

      {joinedOn && (
        <Block name="joined_on" title={t('clubImport.questions.joinedOn.title')} missing={missing.includes('joined_on')}>
          <p className="text-body-medium">{t('clubImport.questions.joinedOn.text', { count: joinedOn.count })}</p>
          <div className="flex max-w-xs flex-col gap-1">
            <label htmlFor={dateId} className="text-title-small text-on-surface-variant">
              {t('clubImport.questions.joinedOn.label')}
            </label>
            <Input
              id={dateId}
              name={dateId}
              type="date"
              required
              value={answers.joinedOn}
              // The answers to duplicate rows belong to the date that made them duplicates.
              onChange={(e) => set({ joinedOn: e.target.value, rows: {} })}
              aria-invalid={missing.includes('joined_on') || undefined}
              aria-describedby={missing.includes('joined_on') ? `${questionId('joined_on')}-error` : undefined}
            />
          </div>
        </Block>
      )}

      {keys.includes('duplicates') && !staleDate && (
        <Block name="duplicates" title={t('clubImport.questions.duplicates.title')} missing={missing.includes('duplicates')}>
          <p className="text-body-medium">{t('clubImport.questions.duplicates.text')}</p>
          {preview.duplicates.some((d) => d.shared) && <p className="text-body-medium">{t('clubImport.questions.duplicates.textOwn')}</p>}
          {preview.duplicates.some((d) => !d.shared) && (
            <p className="text-body-medium" data-import-fixed-date="">
              {t('clubImport.questions.duplicates.fixedDate')}
            </p>
          )}
          <p className="text-body-medium text-on-surface-variant">{t('clubImport.questions.duplicates.omitHint')}</p>
          <ul className="flex flex-col gap-4">
            {preview.duplicates.map((row) => (
              <Duplicate
                key={row.line}
                row={row}
                answer={answers.rows[row.line]}
                last={isLastRow(preview, answers, row)}
                missing={missing.includes('duplicates')}
                onChange={(answer) => {
                  const rows = { ...answers.rows };
                  if (answer) rows[row.line] = answer;
                  else delete rows[row.line];
                  set({ rows });
                }}
              />
            ))}
          </ul>
          {preview.duplicatesTruncated && <p className="text-body-medium">{t('clubImport.questions.duplicates.truncated')}</p>}
        </Block>
      )}

      {postalCode && (
        <Block name="postal_code" title={t('clubImport.questions.postalCode.title')} missing={missing.includes('postal_code')}>
          <p className="text-body-medium">{t('clubImport.questions.postalCode.text', { count: postalCode.count })}</p>
          <Examples question={postalCode} />
          <YesNo
            name="postal_code"
            value={answers.fillPostal}
            missing={missing.includes('postal_code')}
            yes={t('clubImport.questions.yes')}
            no={t('clubImport.questions.postalCode.no')}
            onChange={(fillPostal) => set({ fillPostal })}
          />
        </Block>
      )}

      {phone && (
        <Block name="phone" title={t('clubImport.questions.phone.title')} missing={missing.includes('phone')}>
          <p className="text-body-medium">{t('clubImport.questions.phone.text', { count: phone.count })}</p>
          <Examples question={phone} />
          <YesNo
            name="phone"
            value={answers.fillPhone}
            missing={missing.includes('phone')}
            yes={t('clubImport.questions.yes')}
            no={t('clubImport.questions.phone.no')}
            onChange={(fillPhone) => set({ fillPhone })}
          />
        </Block>
      )}
    </>
  );
}

/** In what the row differs from the others of its name, so one can tell whether it is the same person. */
function RowDetails({ row, id }: { row: DuplicateRow; id: string }) {
  const { t } = useTranslation();
  const fields = FIELDS.filter((f) => row.details[f] !== undefined);
  if (fields.length === 0) {
    return (
      <p id={id} className="clear-both text-body-medium text-on-surface-variant">
        {t('clubImport.questions.duplicates.same')}
      </p>
    );
  }
  return (
    <ul id={id} className="clear-both text-body-medium text-on-surface-variant" data-import-duplicate-details="">
      {fields.map((f) => (
        <li key={f} className="wrap-anywhere">
          {t('clubImport.questions.duplicates.detail', {
            field: t(`clubImport.fieldShort.${f}`),
            value: row.details[f] || t('clubImport.preview.empty'),
          })}
        </li>
      ))}
    </ul>
  );
}

function Duplicate({
  row,
  answer,
  last,
  missing,
  onChange,
}: {
  row: DuplicateRow;
  answer: RowAnswer | undefined;
  last: boolean;
  missing: boolean;
  onChange: (answer: RowAnswer | null) => void;
}) {
  const { t, i18n } = useTranslation();
  const id = `vos-import-row-${row.line}`;
  const own = answer !== undefined && 'joinedOn' in answer;
  const omit = answer !== undefined && 'omit' in answer;
  const lacksDate = missing && own && answer.joinedOn === '';
  return (
    <li>
      <fieldset
        className="flex flex-col border-t border-outline-variant pt-3"
        aria-describedby={`${id}-details`}
        data-import-duplicate={row.line}
      >
        <legend className="float-left text-body-large wrap-anywhere">
          {t('clubImport.questions.duplicates.row', { line: row.line, name: row.name, date: formatDate(row.joinedOn, i18n.language) })}
        </legend>
        <RowDetails row={row} id={`${id}-details`} />
        {row.shared && (
          <label className={optionClass}>
            <input type="radio" name={id} value="own" checked={own} onChange={() => onChange({ joinedOn: '' })} className="size-5 shrink-0 accent-primary" />
            <span className="min-w-0 py-2 break-words">{t('clubImport.questions.duplicates.own')}</span>
          </label>
        )}
        {own && (
          <div className="flex max-w-xs flex-col gap-1 pb-2 pl-11">
            <label htmlFor={`${id}-date`} className="text-title-small text-on-surface-variant">
              {t('clubImport.questions.duplicates.ownDate', { line: row.line })}
            </label>
            <Input
              id={`${id}-date`}
              name={`${id}-date`}
              type="date"
              value={answer.joinedOn}
              onChange={(e) => onChange({ joinedOn: e.target.value })}
              aria-invalid={lacksDate || undefined}
              aria-describedby={lacksDate ? `${questionId('duplicates')}-error` : undefined}
            />
          </div>
        )}
        <label className={optionClass}>
          <input
            type="radio"
            name={id}
            value="omit"
            checked={omit}
            disabled={last && !omit}
            onChange={() => onChange({ omit: true })}
            aria-describedby={last && !omit ? `${id}-last` : undefined}
            className="size-5 shrink-0 accent-primary"
          />
          <span className="min-w-0 py-2 break-words">{t('clubImport.questions.duplicates.omit')}</span>
        </label>
        {last && !omit && (
          <p id={`${id}-last`} className="pl-11 text-body-small text-on-surface-variant">
            {t('clubImport.questions.duplicates.last')}
          </p>
        )}
        {answer && (
          <Button
            type="button"
            variant="ghost"
            className={`${wrapButtonClass} self-start`}
            aria-label={t('clubImport.questions.duplicates.resetRow', { line: row.line })}
            onClick={(e) => {
              // The button goes with the choice; the focus stays in the row.
              e.currentTarget.closest('fieldset')?.querySelector<HTMLInputElement>('input[type=radio]:not(:disabled)')?.focus();
              onChange(null);
            }}
          >
            {t('clubImport.questions.duplicates.reset')}
          </Button>
        )}
      </fieldset>
    </li>
  );
}
