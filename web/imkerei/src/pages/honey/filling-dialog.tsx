// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/honey/filling-dialog.tsx: jar types with their
// number, date and best-before date (two years later by default), a
// preview of what the parts of the jar types take from the stock (too
// little is a warning, no lock), "Buchen", then the warnings of the server
// and "Etiketten drucken". Online only: no lib/save.ts, no offline queue;
// stock and lots need the server.
import { Plus, Trash2, TriangleAlert } from 'lucide-react';
import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Textarea } from '@vereinos/ui/components/textarea';
import { useCreateFillings, useJarTypes, useStockItems } from '@/api/hooks';
import { Field, selectClass } from '@/components/field';
import { Modal } from '@/components/modal';
import { useOfflineReason } from '@/components/offline-reason';
import { ErrorView, Loading } from '@/components/states';
import { formatNumber, localDay, toInstant } from '@/lib/format';
import { defaultBestBefore, fillingKg, fillingPreview, formatFillWeight } from '@/lib/honey';
import { useStockQuantity } from '@/lib/stock-units';
import { type FillingResult, type HoneyLot, MAX_FILLING_LINES, MAX_FILLING_NOTE, MAX_JAR_COUNT, type StockUnit } from '@/types';
import { fieldError, HoneyErrorText, SHEET } from './honey-parts';

const DAY = /^\d{4}-\d{2}-\d{2}$/;

interface Line {
  jarTypeId: string;
  count: string;
}

/** A number of jars the server takes: whole, 1 to 10 000; else null. */
export function jarCountOf(text: string): number | null {
  const v = text.trim();
  if (!/^\d+$/.test(v)) return null;
  const n = Number(v);
  return n >= 1 && n <= MAX_JAR_COUNT ? n : null;
}

const asStockUnit = (u: string): StockUnit | null => (u === 'g' || u === 'ml' || u === 'pcs' ? u : null);

function Quantity({ value, unit }: { value: number; unit: string }) {
  const { i18n } = useTranslation();
  const quantity = useStockQuantity();
  const u = asStockUnit(unit);
  return <>{u ? quantity(value, u) : `${formatNumber(value, i18n.language, 3)} ${unit}`}</>;
}

/** The answer of "Buchen": warnings of the server for parts short of stock, then the labels. */
function Booked({ result, newFillings, onLabels, onClose }: { result: FillingResult; newFillings: string[]; onLabels: (id: string) => void; onClose: () => void }) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col gap-4">
      <p className="text-body-large" role="status">
        {t('honey.filling.booked', { count: newFillings.length })}
      </p>
      {result.stockWarnings.length > 0 && (
        <section className="bg-error-container text-on-error-container flex flex-col gap-2 rounded-large p-4" role="alert">
          <p className="text-title-small flex items-center gap-2">
            <TriangleAlert aria-hidden="true" className="size-5 shrink-0" />
            {t('honey.filling.warningsTitle')}
          </p>
          <ul className="flex flex-col gap-1">
            {result.stockWarnings.map((w) => (
              <li key={w.itemId} className="text-body-medium break-words">
                {w.itemName}: <Quantity value={w.needed} unit={w.unit} /> {t('honey.filling.needed')} ·{' '}
                <Quantity value={w.available} unit={w.unit} /> {t('honey.filling.available')}
              </li>
            ))}
          </ul>
          <p className="text-body-small">{t('honey.filling.warningsHint')}</p>
        </section>
      )}
      <div className="flex flex-wrap justify-end gap-2">
        <Button type="button" variant="ghost" onClick={onClose}>
          {t('honey.filling.done')}
        </Button>
        {newFillings[0] && (
          <Button type="button" onClick={() => onLabels(newFillings[0]!)}>
            {t('honey.filling.printLabels')}
          </Button>
        )}
      </div>
    </div>
  );
}

function FillingForm({ lot, onLabels, onClose }: { lot: HoneyLot; onLabels: (id: string) => void; onClose: () => void }) {
  const { t, i18n } = useTranslation();
  const jarTypes = useJarTypes();
  const items = useStockItems(false);
  const create = useCreateFillings(lot.id);
  const offline = useOfflineReason({ text: t('honey.filling.offline') });
  const today = localDay(new Date().toISOString());
  const [lines, setLines] = useState<Line[]>([{ jarTypeId: '', count: '' }]);
  const [day, setDay] = useState(today);
  const [bestBefore, setBestBefore] = useState<string | null>(null);
  const [note, setNote] = useState('');
  const [tried, setTried] = useState(false);
  const [result, setResult] = useState<{ lot: FillingResult; fillings: string[] } | null>(null);
  const previewId = useId();

  if (jarTypes.isPending || items.isPending) return <Loading />;
  if (jarTypes.isError) return <ErrorView error={jarTypes.error} retry={() => void jarTypes.refetch()} />;
  if (result) return <Booked result={result.lot} newFillings={result.fillings} onLabels={onLabels} onClose={onClose} />;

  const active = jarTypes.data.filter((j) => !j.archived);
  const bestBeforeValue = bestBefore ?? (DAY.test(day) ? defaultBestBefore(day) : '');
  const parsed = lines.map((l) => ({ jarTypeId: l.jarTypeId, jarCount: jarCountOf(l.count) ?? 0 }));
  const preview = fillingPreview(parsed, active, items.data ?? []);
  const kg = fillingKg(parsed, active);
  const tooMuch = kg > lot.remainingKg + 1e-9;
  const lineErrors = lines.map((l, i) => ({
    jarType:
      (l.jarTypeId === '' && 'validation.required') ||
      (lines.findIndex((x) => x.jarTypeId === l.jarTypeId) !== i && 'honey.validation.jarTypeTwice'),
    count: jarCountOf(l.count) === null && 'honey.validation.jarCount',
  }));
  const errors = {
    day: !DAY.test(day) && 'validation.date',
    bestBefore: (!DAY.test(bestBeforeValue) && 'validation.date') || (bestBeforeValue <= day && 'honey.validation.bestBefore'),
    note: [...note.trim()].length > MAX_FILLING_NOTE && 'validation.tooLong',
  };
  const invalid = Object.values(errors).some(Boolean) || lineErrors.some((e) => e.jarType || e.count) || tooMuch;
  const setLine = (i: number, change: Partial<Line>) => setLines(lines.map((l, j) => (j === i ? { ...l, ...change } : l)));

  const book = () => {
    setTried(true);
    if (invalid) return;
    const before = new Set(lot.fillings.map((f) => f.id));
    create.mutate(
      {
        date: toInstant(day, ''),
        bestBefore: toInstant(bestBeforeValue, ''),
        ...(note.trim() ? { note: note.trim() } : {}),
        lines: parsed,
      },
      { onSuccess: (l) => setResult({ lot: l, fillings: l.fillings.filter((f) => !before.has(f.id)).map((f) => f.id) }) },
    );
  };

  if (active.length === 0) {
    return (
      <div className="flex flex-col gap-4">
        <p className="text-body-large">{t('honey.filling.noJarTypes')}</p>
        <div className="flex flex-wrap justify-end gap-2">
          <Button type="button" variant="ghost" onClick={onClose}>
            {t('action.cancel')}
          </Button>
          <Button asChild>
            <Link to="/honey/jar-types">{t('honey.filling.toJarTypes')}</Link>
          </Button>
        </div>
      </div>
    );
  }

  return (
    <form
      noValidate
      className="flex flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        book();
      }}
    >
      <p className="text-body-medium text-on-surface-variant">
        {t('honey.filling.remaining', { kg: formatNumber(lot.remainingKg, i18n.language, 3) })}
      </p>
      <fieldset className="flex flex-col gap-3">
        <legend className="text-title-small mb-1">{t('honey.filling.lines')}</legend>
        {lines.map((l, i) => (
          <div key={i} className="bg-surface-container-low flex flex-wrap items-end gap-2 rounded-medium p-3">
            <Field className="min-w-40 grow" label={t('honey.filling.jarType', { n: i + 1 })} error={fieldError(tried && lineErrors[i]!.jarType)}>
              <select className={selectClass()} value={l.jarTypeId} onChange={(e) => setLine(i, { jarTypeId: e.target.value })}>
                <option value="">{t('honey.filling.choose')}</option>
                {active.map((j) => (
                  <option key={j.id} value={j.id}>
                    {t('honey.jarType.option', { name: j.name, weight: formatFillWeight(j.fillWeightG, i18n.language) })}
                  </option>
                ))}
              </select>
            </Field>
            <Field className="w-28" label={t('honey.filling.count', { n: i + 1 })} error={fieldError(tried && lineErrors[i]!.count)}>
              <Input inputMode="numeric" autoComplete="off" value={l.count} onChange={(e) => setLine(i, { count: e.target.value })} />
            </Field>
            {lines.length > 1 && (
              <Button
                type="button"
                variant="ghost"
                size="icon"
                aria-label={t('honey.filling.removeLine', { n: i + 1 })}
                onClick={() => setLines(lines.filter((_, j) => j !== i))}
              >
                <Trash2 aria-hidden="true" />
              </Button>
            )}
          </div>
        ))}
        {lines.length < MAX_FILLING_LINES && (
          <div>
            <Button type="button" variant="outline" onClick={() => setLines([...lines, { jarTypeId: '', count: '' }])}>
              <Plus aria-hidden="true" />
              {t('honey.filling.addLine')}
            </Button>
          </div>
        )}
      </fieldset>
      <div className="medium:grid-cols-2 grid items-start gap-3">
        <Field label={t('honey.filling.date')} error={fieldError(tried && errors.day)}>
          <Input type="date" value={day} onChange={(e) => setDay(e.target.value)} />
        </Field>
        <Field label={t('honey.filling.bestBefore')} hint={t('honey.filling.bestBeforeHint')} error={fieldError(tried && errors.bestBefore)}>
          <Input type="date" value={bestBeforeValue} onChange={(e) => setBestBefore(e.target.value)} />
        </Field>
      </div>
      <Field label={t('honey.filling.note')} error={fieldError(tried && errors.note)}>
        <Textarea rows={2} maxLength={MAX_FILLING_NOTE} value={note} onChange={(e) => setNote(e.target.value)} />
      </Field>
      <section aria-labelledby={previewId} className="flex flex-col gap-2">
        <h3 id={previewId} className="text-title-small">
          {t('honey.filling.preview')}
        </h3>
        <p className={tooMuch ? 'text-body-medium text-error' : 'text-body-medium'}>
          {t(tooMuch ? 'honey.filling.honeyTooMuch' : 'honey.filling.honey', { kg: formatNumber(kg, i18n.language, 3) })}
        </p>
        {preview.length === 0 ? (
          <p className="text-body-medium text-on-surface-variant">{t('honey.filling.noParts')}</p>
        ) : (
          <ul className="flex flex-col gap-1">
            {preview.map((p) => (
              <li key={p.itemId} className="text-body-medium flex flex-wrap items-center gap-x-2 break-words">
                {p.short && <TriangleAlert aria-hidden="true" className="text-error size-4 shrink-0" />}
                <span>
                  {p.name}: <Quantity value={p.needed} unit={p.unit} />
                </span>
                <span className={p.short ? 'text-error' : 'text-on-surface-variant'}>
                  {p.available === null ? (
                    t('honey.filling.notInStock')
                  ) : p.short ? (
                    <>
                      {t('honey.filling.short')} (<Quantity value={p.available} unit={p.unit} /> {t('honey.filling.available')})
                    </>
                  ) : (
                    <>
                      (<Quantity value={p.available} unit={p.unit} /> {t('honey.filling.available')})
                    </>
                  )}
                </span>
              </li>
            ))}
          </ul>
        )}
        {preview.some((p) => p.short) && <p className="text-body-small text-on-surface-variant">{t('honey.filling.shortHint')}</p>}
      </section>
      <HoneyErrorText error={create.error} />
      {offline.reason}
      <div className="flex flex-wrap justify-end gap-2">
        <Button type="button" variant="ghost" onClick={onClose}>
          {t('action.cancel')}
        </Button>
        <Button type="submit" disabled={create.isPending || !offline.online} aria-describedby={offline.describedBy}>
          {t('honey.filling.book')}
        </Button>
      </div>
    </form>
  );
}

export function FillingDialog({ open, lot, onLabels, onClose }: { open: boolean; lot: HoneyLot; onLabels: (id: string) => void; onClose: () => void }) {
  const { t } = useTranslation();
  const titleId = useId();
  return (
    <Modal open={open} labelledBy={titleId} onClose={onClose} className={SHEET}>
      <h2 id={titleId} className="text-headline-small mb-4 break-words">
        {t('honey.filling.title', { lot: lot.lotNumber })}
      </h2>
      <FillingForm lot={lot} onLabels={onLabels} onClose={onClose} />
    </Modal>
  );
}
