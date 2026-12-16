// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/honey/print/honey-labels-print.tsx, only its
// form: filling, label sheet (buckets and hobbocks start with the large
// one, other containers with the last one chosen on this device),
// number, empty fields of a started sheet, country of origin and an extra
// line. The server renders the sheets (internal/ui/honeylabels.go); this
// opens its page in a new tab. Origin and extra line go only in the URL.
import { Printer } from 'lucide-react';
import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { useJarTypes } from '@/api/hooks';
import { Field, selectClass } from '@/components/field';
import { Modal } from '@/components/modal';
import { useOnline } from '@/lib/online';
import { formatDate } from '@/lib/format';
import { defaultLabelFormat, labelsUrl, labelTextOk, storeLabelFormat } from '@/lib/honey';
import { type HoneyLot, LABEL_FORMATS, type LabelFormat, MAX_LABEL_EXTRA, MAX_LABEL_ORIGIN, MAX_LABELS } from '@/types';
import { fieldError, ServerLink, SHEET } from './honey-parts';

/** A whole number from 0 to max as typed; else null. */
export function wholeOf(text: string, max: number): number | null {
  const v = text.trim();
  if (!/^\d+$/.test(v)) return null;
  const n = Number(v);
  return n <= max ? n : null;
}

function LabelsForm({ lot, fillingId, onClose }: { lot: HoneyLot; fillingId: string; onClose: () => void }) {
  const { t, i18n } = useTranslation();
  const online = useOnline();
  const reasonId = useId();
  const [filling, setFilling] = useState(fillingId);
  const chosen = lot.fillings.find((f) => f.id === filling);
  const jarTypes = useJarTypes();
  const kind = jarTypes.data?.find((j) => j.id === chosen?.jarTypeId)?.kind;
  const [picked, setPicked] = useState<LabelFormat | null>(null);
  const format = picked ?? defaultLabelFormat(kind);
  const [count, setCount] = useState<string | null>(null);
  const [skip, setSkip] = useState('0');
  const [origin, setOrigin] = useState(() => t('honey.labels.originDefault'));
  const [extra, setExtra] = useState('');
  const perSheet = LABEL_FORMATS.find((f) => f.id === format)!.perSheet;
  const countValue = count ?? String(Math.min(chosen?.jarCount ?? 0, MAX_LABELS));
  const errors = {
    count: wholeOf(countValue, MAX_LABELS) === null && 'honey.validation.labelCount',
    skip: wholeOf(skip, perSheet - 1) === null && 'honey.validation.skip',
    origin: !labelTextOk(origin, MAX_LABEL_ORIGIN) && 'honey.validation.labelText',
    extra: !labelTextOk(extra, MAX_LABEL_EXTRA) && 'honey.validation.labelText',
  };
  const invalid = !chosen || Object.values(errors).some(Boolean);
  const href = chosen
    ? labelsUrl(lot.id, {
        filling: chosen.id,
        format,
        count: wholeOf(countValue, MAX_LABELS) ?? 0,
        skip: wholeOf(skip, perSheet - 1) ?? 0,
        origin,
        extra,
      })
    : '';

  return (
    <div className="flex flex-col gap-4">
      <Field label={t('honey.labels.filling')}>
        <select
          className={selectClass()}
          value={filling}
          onChange={(e) => {
            setFilling(e.target.value);
            setCount(null);
            setPicked(null);
          }}
        >
          {lot.fillings.map((f) => (
            <option key={f.id} value={f.id}>
              {t('honey.labels.fillingOption', { date: formatDate(f.date, i18n.language), count: f.jarCount, jar: f.jarTypeName })}
            </option>
          ))}
        </select>
      </Field>
      <Field label={t('honey.labels.format')}>
        <select
          className={selectClass()}
          value={format}
          onChange={(e) => {
            const f = e.target.value as LabelFormat;
            setPicked(f);
            storeLabelFormat(f);
          }}
        >
          {LABEL_FORMATS.map((f) => (
            <option key={f.id} value={f.id}>
              {t(`honey.labels.formats.${f.id}`)}
            </option>
          ))}
        </select>
      </Field>
      <div className="grid grid-cols-2 items-start gap-3">
        <Field label={t('honey.labels.count')} hint={t('honey.labels.countHint', { max: MAX_LABELS })} error={fieldError(errors.count)}>
          <Input inputMode="numeric" autoComplete="off" value={countValue} onChange={(e) => setCount(e.target.value)} />
        </Field>
        <Field label={t('honey.labels.skip')} hint={t('honey.labels.skipHint', { max: perSheet - 1 })} error={fieldError(errors.skip)}>
          <Input inputMode="numeric" autoComplete="off" value={skip} onChange={(e) => setSkip(e.target.value)} />
        </Field>
      </div>
      <Field label={t('honey.labels.origin')} error={fieldError(errors.origin)}>
        <Input autoComplete="off" maxLength={MAX_LABEL_ORIGIN} value={origin} onChange={(e) => setOrigin(e.target.value)} />
      </Field>
      <Field label={t('honey.labels.extra')} hint={t('honey.labels.extraHint')} error={fieldError(errors.extra)}>
        <Input autoComplete="off" maxLength={MAX_LABEL_EXTRA} value={extra} onChange={(e) => setExtra(e.target.value)} />
      </Field>
      <p className="text-body-small text-on-surface-variant">{t('honey.labels.template')}</p>
      {!online && (
        <p id={reasonId} className="text-body-small text-on-surface-variant">
          {t('honey.labels.offline')}
        </p>
      )}
      <div className="flex flex-wrap justify-end gap-2">
        <Button type="button" variant="ghost" onClick={onClose}>
          {t('action.cancel')}
        </Button>
        <ServerLink href={href} newTab variant="default" offlineReason={!online ? reasonId : invalid ? `${reasonId}-invalid` : undefined}>
          <Printer aria-hidden="true" />
          {t('honey.labels.open')}
        </ServerLink>
      </div>
      {online && invalid && (
        <p id={`${reasonId}-invalid`} className="sr-only">
          {t('honey.labels.invalid')}
        </p>
      )}
    </div>
  );
}

/** The labels of a filling of the lot; fillingId null is closed. */
export function LabelsDialog({ lot, fillingId, onClose }: { lot: HoneyLot; fillingId: string | null; onClose: () => void }) {
  const { t } = useTranslation();
  const titleId = useId();
  return (
    <Modal open={fillingId !== null} labelledBy={titleId} onClose={onClose} className={SHEET}>
      <h2 id={titleId} className="text-headline-small mb-4 break-words">
        {t('honey.labels.title', { lot: lot.lotNumber })}
      </h2>
      {fillingId !== null && <LabelsForm lot={lot} fillingId={fillingId} onClose={onClose} />}
    </Modal>
  );
}
