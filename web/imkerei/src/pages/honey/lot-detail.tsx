// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/honey/honey-lot-card.tsx and honey-lot-dialog.tsx
// as a page of its own: the data of a lot to change, close or (without
// fillings) delete; its harvests; the withdrawal conflicts with their
// confirmation (E1, new); the fillings with labels and delete; the trace
// with links to the print page and the CSV of the server. Only with
// network.
import { Download, Lock, LockOpen, Printer, Save, ShieldCheck, Tag, Trash2, TriangleAlert } from 'lucide-react';
import { type ReactNode, useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate, useParams } from 'react-router';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Textarea } from '@vereinos/ui/components/textarea';
import {
  useConfirmWithdrawal,
  useDeleteFilling,
  useDeleteHoneyLot,
  useHoneyLot,
  useLotTrace,
  useUpdateHoneyLot,
} from '@/api/hooks';
import { useSaleTrace } from '@/api/sales-hooks';
import { AttachmentsPanel } from '@/components/attachments-panel';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { Field } from '@/components/field';
import { Modal } from '@/components/modal';
import { useOfflineReason } from '@/components/offline-reason';
import { PageHeader } from '@/components/page';
import { ErrorView, ForbiddenPage, Loading } from '@/components/states';
import { formatDate, formatNumber, localDay, numberText, toInstant } from '@/lib/format';
import { lastLockedDay, waterOf } from '@/lib/harvests';
import { traceUrl, validLotNumber } from '@/lib/honey';
import { usePermissions } from '@/lib/permissions';
import {
  type HoneyFilling,
  type HoneyLot,
  type HoneyLotChange,
  MAX_ACK_NOTE,
  MAX_CONTAINER,
  MAX_HONEY_TYPE,
  MAX_LOT_NOTES,
  MAX_HONEY_LOT_NUMBER,
  MAX_WATER_CONTENT,
  MIN_WATER_CONTENT,
} from '@/types';
import { WaterRatingText } from '../harvest/harvest-parts';
import { buyerText } from '../sales/sales-parts';
import { FillingDialog } from './filling-dialog';
import { fieldError, HoneyErrorText, ServerLink, SHEET } from './honey-parts';
import { LabelsDialog } from './labels-dialog';
import { lotKgOf } from './lot-create-dialog';

interface Offline {
  online: boolean;
  describedBy?: string;
}

const DAY = /^\d{4}-\d{2}-\d{2}$/;

function Section({ title, children }: { title: string; children: ReactNode }) {
  const id = useId();
  return (
    <section className="flex flex-col gap-3" aria-labelledby={id}>
      <h2 id={id} className="text-title-large">
        {title}
      </h2>
      {children}
    </section>
  );
}

/** The conflicts of the harvests, red; filling waits for "Geprüft" with a note. */
function Conflicts({ lot, offline }: { lot: HoneyLot; offline: Offline }) {
  const { t, i18n } = useTranslation();
  const confirm = useConfirmWithdrawal(lot.id);
  const [asking, setAsking] = useState(false);
  const [note, setNote] = useState('');
  const [tried, setTried] = useState(false);
  const titleId = useId();
  if (lot.withdrawalConflicts.length === 0) return null;
  const noteError = (note.trim() === '' && 'validation.required') || ([...note.trim()].length > MAX_ACK_NOTE && 'validation.tooLong');
  const close = () => {
    setAsking(false);
    setTried(false);
    confirm.reset();
  };
  const ack = lot.withdrawalAck;

  return (
    <section aria-labelledby={titleId} className="bg-error-container text-on-error-container flex flex-col gap-3 rounded-large p-4">
      <h2 id={titleId} className="text-title-large flex items-center gap-2">
        <TriangleAlert aria-hidden="true" className="size-6 shrink-0" />
        {t('honey.conflicts.title')}
      </h2>
      <p className="text-body-medium">{t(ack ? 'honey.conflicts.confirmedText' : 'honey.conflicts.text')}</p>
      <ul className="flex flex-col gap-2">
        {lot.withdrawalConflicts.map((c, i) => (
          <li key={`${c.hiveId}|${c.product}|${c.treatmentDate}|${i}`} className="flex flex-col gap-0.5">
            <span className="text-title-small break-words">{c.hiveName}</span>
            <span className="text-body-medium break-words">{t('harvest.conflicts.product', { product: c.product })}</span>
            <span className="text-body-medium">{t('harvest.conflicts.treated', { date: formatDate(c.treatmentDate, i18n.language) })}</span>
            <span className="text-body-medium">
              {t('harvest.conflicts.until', { date: formatDate(lastLockedDay(c.until), i18n.language) })}
            </span>
            <span className="text-body-medium">{t('honey.conflicts.harvest', { date: formatDate(c.harvestDate, i18n.language) })}</span>
          </li>
        ))}
      </ul>
      {ack ? (
        <p className="text-body-medium break-words">
          {t(ack.confirmedBySelf ? 'honey.conflicts.ackBySelf' : 'honey.conflicts.ack', {
            date: formatDate(ack.confirmedAt, i18n.language),
            note: ack.note,
          })}
        </p>
      ) : (
        <div>
          <Button type="button" onClick={() => setAsking(true)} disabled={!offline.online} aria-describedby={offline.describedBy}>
            <ShieldCheck aria-hidden="true" />
            {t('honey.conflicts.confirm')}
          </Button>
        </div>
      )}
      <Modal open={asking} labelledBy={`${titleId}-dialog`} onClose={close} className={SHEET}>
        <form
          noValidate
          className="flex flex-col gap-4"
          onSubmit={(e) => {
            e.preventDefault();
            setTried(true);
            if (noteError) return;
            confirm.mutate(note.trim(), { onSuccess: close });
          }}
        >
          <h2 id={`${titleId}-dialog`} className="text-headline-small">
            {t('honey.conflicts.dialogTitle')}
          </h2>
          <p className="text-body-medium text-on-surface-variant">{t('honey.conflicts.dialogText')}</p>
          <Field label={t('honey.conflicts.note')} hint={t('honey.conflicts.noteHint')} error={fieldError(tried && noteError)}>
            <Textarea rows={3} maxLength={MAX_ACK_NOTE} value={note} onChange={(e) => setNote(e.target.value)} />
          </Field>
          <HoneyErrorText error={confirm.error} />
          {!offline.online && <p className="text-body-small text-on-surface-variant">{t('honey.offline')}</p>}
          <div className="flex flex-wrap justify-end gap-2">
            <Button type="button" variant="ghost" onClick={close}>
              {t('action.cancel')}
            </Button>
            <Button type="submit" disabled={confirm.isPending || !offline.online}>
              {t('honey.conflicts.dialogConfirm')}
            </Button>
          </div>
        </form>
      </Modal>
    </section>
  );
}

/** Number, type, date, quantity, container, water and note; number and type stay once jars were filled. */
function DataSection({ lot, offline }: { lot: HoneyLot; offline: Offline }) {
  const { t, i18n } = useTranslation();
  const update = useUpdateHoneyLot(lot.id);
  const filled = lot.fillings.length > 0;
  const [lotNumber, setLotNumber] = useState(lot.lotNumber);
  const [honeyType, setHoneyType] = useState(lot.honeyType);
  const [day, setDay] = useState(localDay(lot.harvestDate));
  const [quantity, setQuantity] = useState(numberText(lot.quantityKg, i18n.language));
  const [container, setContainer] = useState(lot.container ?? '');
  const [water, setWater] = useState(lot.waterContent !== null ? numberText(lot.waterContent, i18n.language) : '');
  const [notes, setNotes] = useState(lot.notes ?? '');
  const [tried, setTried] = useState(false);
  const waterValue = waterOf(water);
  const errors = {
    lotNumber: !validLotNumber(lotNumber) && 'honey.validation.lotNumber',
    honeyType: (honeyType.trim() === '' && 'validation.required') || ([...honeyType.trim()].length > MAX_HONEY_TYPE && 'validation.tooLong'),
    day: !DAY.test(day) && 'validation.date',
    quantity: lotKgOf(quantity) === null && 'honey.validation.quantity',
    container: [...container.trim()].length > MAX_CONTAINER && 'validation.tooLong',
    water: waterValue === undefined && 'harvest.validation.water',
    notes: [...notes.trim()].length > MAX_LOT_NOTES && 'validation.tooLong',
  };
  const shown = (key: keyof typeof errors) => fieldError(tried && errors[key]);

  const save = () => {
    setTried(true);
    if (Object.values(errors).some(Boolean)) return;
    const change: HoneyLotChange = {
      harvestDate: toInstant(day, ''),
      quantityKg: lotKgOf(quantity)!,
      container: container.trim() || null,
      waterContent: waterValue ?? null,
      notes: notes.trim() || null,
    };
    if (lotNumber.trim() !== lot.lotNumber) change.lotNumber = lotNumber.trim();
    if (honeyType.trim() !== lot.honeyType) change.honeyType = honeyType.trim();
    update.mutate(change);
  };

  return (
    <Section title={t('honey.data.title')}>
      <form
        noValidate
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          save();
        }}
      >
        <div className="medium:grid-cols-2 grid items-start gap-3">
          <Field label={t('honey.field.lotNumber')} hint={filled ? t('honey.data.fixed') : undefined} error={shown('lotNumber')}>
            <Input autoComplete="off" maxLength={MAX_HONEY_LOT_NUMBER} value={lotNumber} disabled={filled} onChange={(e) => setLotNumber(e.target.value)} />
          </Field>
          <Field label={t('honey.field.honeyType')} hint={filled ? t('honey.data.fixed') : undefined} error={shown('honeyType')}>
            <Input autoComplete="off" maxLength={MAX_HONEY_TYPE} value={honeyType} disabled={filled} onChange={(e) => setHoneyType(e.target.value)} />
          </Field>
          <Field label={t('honey.field.harvestDate')} error={shown('day')}>
            <Input type="date" value={day} onChange={(e) => setDay(e.target.value)} />
          </Field>
          <Field
            label={t('honey.field.quantity')}
            hint={t('honey.data.quantityHint', { kg: formatNumber(lot.filledKg, i18n.language, 3) })}
            error={shown('quantity')}
          >
            <Input inputMode="decimal" autoComplete="off" value={quantity} onChange={(e) => setQuantity(e.target.value)} />
          </Field>
          <Field label={t('honey.field.container')} error={shown('container')}>
            <Input autoComplete="off" maxLength={MAX_CONTAINER} value={container} onChange={(e) => setContainer(e.target.value)} />
          </Field>
          <Field
            label={t('honey.field.water')}
            hint={t('harvest.field.waterHint', { min: MIN_WATER_CONTENT, max: MAX_WATER_CONTENT })}
            error={shown('water')}
          >
            <Input inputMode="decimal" autoComplete="off" value={water} onChange={(e) => setWater(e.target.value)} />
          </Field>
        </div>
        <div className="flex flex-col gap-1">
          <p className="text-label-large text-on-surface-variant">{t('harvest.water.rating')}</p>
          <WaterRatingText rating={lot.waterContentRating} />
        </div>
        <Field label={t('honey.field.notes')} hint={t('honey.field.notesHint')} error={shown('notes')}>
          <Textarea rows={3} maxLength={MAX_LOT_NOTES} value={notes} onChange={(e) => setNotes(e.target.value)} />
        </Field>
        <HoneyErrorText error={update.error} />
        <div>
          <Button type="submit" disabled={update.isPending || !offline.online} aria-describedby={offline.describedBy}>
            <Save aria-hidden="true" />
            {t('honey.data.save')}
          </Button>
        </div>
      </form>
    </Section>
  );
}

function HarvestsSection({ lot }: { lot: HoneyLot }) {
  const { t, i18n } = useTranslation();
  return (
    <Section title={t('honey.harvests.title')}>
      {lot.harvests.length === 0 ? (
        <p className="text-body-large text-on-surface-variant">{t('honey.harvests.none')}</p>
      ) : (
        <ul className="bg-surface-container-low divide-outline-variant flex flex-col divide-y rounded-large">
          {lot.harvests.map((h) => (
            <li key={h.id} className="flex flex-wrap items-center justify-between gap-2 px-4 py-2">
              <Link
                to={`/harvests/${h.id}`}
                className="text-title-medium text-primary inline-flex min-h-12 items-center underline-offset-4 hover:underline"
              >
                {formatDate(h.date, i18n.language)}
              </Link>
              <span className="text-body-medium text-on-surface-variant break-words">
                {[h.apiaryName, h.totalWeight !== null ? `${formatNumber(h.totalWeight, i18n.language, 1)} ${h.totalWeightUnit}` : '']
                  .filter(Boolean)
                  .join(' · ')}
              </span>
            </li>
          ))}
        </ul>
      )}
    </Section>
  );
}

/** "Abfüllen" waits for the confirmation and a lot that is open; each filling with its labels and delete. */
function FillingsSection({ lot, offline }: { lot: HoneyLot; offline: Offline }) {
  const { t, i18n } = useTranslation();
  const remove = useDeleteFilling();
  const [filling, setFilling] = useState(false);
  const [labelsFor, setLabelsFor] = useState<string | null>(null);
  const [deleting, setDeleting] = useState<HoneyFilling | null>(null);
  const lockId = useId();
  const lock = lot.closed ? 'honey.fillings.closed' : lot.needsWithdrawalAck ? 'honey.fillings.needsAck' : null;

  return (
    <Section title={t('honey.fillings.title')}>
      <p className="text-body-medium text-on-surface-variant">
        {t('honey.fillings.summary', {
          filled: formatNumber(lot.filledKg, i18n.language, 1),
          remaining: formatNumber(lot.remainingKg, i18n.language, 1),
        })}
      </p>
      {lock && (
        <p id={lockId} className="text-body-medium text-on-surface-variant">
          {t(lock)}
        </p>
      )}
      <div>
        <Button
          type="button"
          onClick={() => setFilling(true)}
          disabled={!!lock || !offline.online}
          aria-describedby={lock ? lockId : offline.describedBy}
        >
          {t('honey.fillings.fill')}
        </Button>
      </div>
      {lot.fillings.length === 0 ? (
        <p className="text-body-large text-on-surface-variant">{t('honey.fillings.none')}</p>
      ) : (
        <ul className="bg-surface-container-low divide-outline-variant flex flex-col divide-y rounded-large">
          {lot.fillings.map((f) => (
            <li key={f.id} className="flex flex-wrap items-center justify-between gap-2 px-4 py-2">
              <span className="flex min-w-0 flex-col">
                <span className="text-body-large break-words">
                  {t('honey.fillings.row', { count: f.jarCount, jar: f.jarTypeName, date: formatDate(f.date, i18n.language) })}
                </span>
                <span className="text-body-medium text-on-surface-variant">
                  {t('honey.fillings.rowMeta', {
                    kg: formatNumber(f.honeyKg, i18n.language, 3),
                    date: formatDate(f.bestBefore, i18n.language),
                  })}
                </span>
              </span>
              <span className="flex flex-wrap gap-1">
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => setLabelsFor(f.id)}
                  aria-label={t('honey.fillings.labelsFor', { date: formatDate(f.date, i18n.language), jar: f.jarTypeName })}
                >
                  <Tag aria-hidden="true" />
                  {t('honey.fillings.labels')}
                </Button>
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  aria-label={t('honey.fillings.delete', { date: formatDate(f.date, i18n.language), jar: f.jarTypeName })}
                  title={t('honey.fillings.delete', { date: formatDate(f.date, i18n.language), jar: f.jarTypeName })}
                  onClick={() => setDeleting(f)}
                  disabled={!offline.online}
                  aria-describedby={offline.describedBy}
                >
                  <Trash2 aria-hidden="true" />
                </Button>
              </span>
            </li>
          ))}
        </ul>
      )}
      <HoneyErrorText error={remove.error} />
      <FillingDialog
        open={filling}
        lot={lot}
        onClose={() => setFilling(false)}
        onLabels={(id) => {
          setFilling(false);
          setLabelsFor(id);
        }}
      />
      <LabelsDialog lot={lot} fillingId={labelsFor} onClose={() => setLabelsFor(null)} />
      <ConfirmDialog
        open={deleting !== null}
        title={t('honey.fillings.deleteTitle')}
        text={t('honey.fillings.deleteText')}
        confirm={t('action.delete')}
        offlineText={t('honey.offline')}
        busy={remove.isPending}
        onCancel={() => setDeleting(null)}
        onConfirm={() => deleting && remove.mutate(deleting.id, { onSettled: () => setDeleting(null) })}
      />
    </Section>
  );
}

/** Harvests, hives and treatments, and the fillings with the jars left, as the server traces them. */
function TraceSection({ lot, online }: { lot: HoneyLot; online: boolean }) {
  const { t, i18n } = useTranslation();
  const trace = useLotTrace(lot.id, online);
  const reasonId = useId();
  let body: ReactNode;
  if (!online) body = null;
  else if (trace.isPending) body = <Loading />;
  else if (trace.isError) body = <ErrorView error={trace.error} retry={() => void trace.refetch()} />;
  else {
    const tr = trace.data;
    body = (
      <>
        <p className="text-body-medium text-on-surface-variant">{t('honey.trace.window', { days: tr.windowDays })}</p>
        <ul className="flex flex-col gap-3">
          {tr.harvests.map((h) => (
            <li key={h.id} className="bg-surface-container-low flex flex-col gap-2 rounded-large p-4">
              <p className="text-title-medium break-words">
                {t('honey.trace.harvest', { date: formatDate(h.date, i18n.language), apiary: h.apiaryName })}
              </p>
              <ul className="flex flex-col gap-2">
                {h.hives.map((hv, i) => (
                  <li key={`${hv.hiveId ?? 'gone'}-${i}`} className="flex flex-col gap-1">
                    <span className="text-body-large break-words">
                      {hv.deleted ? t('harvest.deletedHive', { name: hv.hiveName }) : hv.hiveName}
                      {' · '}
                      {t('harvest.hives.frames', { count: hv.framesTaken })}
                    </span>
                    {hv.treatments.length === 0 ? (
                      <span className="text-body-medium text-on-surface-variant">{t('honey.trace.noTreatments')}</span>
                    ) : (
                      <ul className="flex flex-col gap-1 ps-4">
                        {hv.treatments.map((tt) => (
                          <li key={tt.actionId} className="text-body-medium flex flex-wrap items-center gap-2 break-words">
                            <span>
                              {t('honey.trace.treatment', { date: formatDate(tt.date, i18n.language), product: tt.product })}
                            </span>
                            {tt.conflict && (
                              <Badge variant="destructive">
                                <TriangleAlert aria-hidden="true" />
                                {t('honey.trace.conflict')}
                              </Badge>
                            )}
                          </li>
                        ))}
                      </ul>
                    )}
                  </li>
                ))}
              </ul>
            </li>
          ))}
        </ul>
        {tr.fillings.length > 0 && (
          <ul className="bg-surface-container-low divide-outline-variant flex flex-col divide-y rounded-large">
            {tr.fillings.map((f) => (
              <li key={f.id} className="text-body-medium px-4 py-2 break-words">
                {t('honey.trace.filling', {
                  date: formatDate(f.date, i18n.language),
                  count: f.jarCount,
                  jar: f.jarTypeName,
                  left: formatNumber(f.stockLeft, i18n.language, 0),
                })}
              </li>
            ))}
          </ul>
        )}
      </>
    );
  }
  return (
    <Section title={t('honey.trace.title')}>
      {body}
      <div className="medium:flex-row medium:flex-wrap flex flex-col gap-2">
        <ServerLink href={traceUrl(lot.id, 'print')} newTab offlineReason={online ? undefined : reasonId}>
          <Printer aria-hidden="true" />
          {t('honey.trace.print')}
        </ServerLink>
        <ServerLink href={traceUrl(lot.id, 'csv')} offlineReason={online ? undefined : reasonId}>
          <Download aria-hidden="true" />
          {t('honey.trace.csv')}
        </ServerLink>
      </div>
      {!online && (
        <p id={reasonId} className="text-body-medium text-on-surface-variant">
          {t('honey.trace.offline')}
        </p>
      )}
    </Section>
  );
}

/**
 * The sales of the lot (3e-ii), with the sales right only: day, receipt,
 * quantity, the copy of the buyer or "anonym", reversals; resellers
 * stand out, as the trace follows the goods to them.
 */
function SalesSection({ lot, online }: { lot: HoneyLot; online: boolean }) {
  const { t, i18n } = useTranslation();
  const trace = useSaleTrace(lot.lotNumber, online);
  let body: ReactNode;
  if (!online) body = <p className="text-body-medium text-on-surface-variant">{t('honey.trace.offline')}</p>;
  else if (trace.isPending) body = <Loading />;
  else if (trace.isError) body = <ErrorView error={trace.error} retry={() => void trace.refetch()} />;
  else if (trace.data.sales.length === 0) body = <p className="text-body-medium text-on-surface-variant">{t('honey.sales.empty')}</p>;
  else {
    body = (
      <ul className="bg-surface-container-low divide-outline-variant flex flex-col divide-y rounded-large">
        {trace.data.sales.map((x, i) => (
          <li key={`${x.saleId}-${i}`} className="flex flex-col gap-1 px-4 py-3">
            <span className="text-body-large flex flex-wrap items-center gap-2 break-words">
              <Link to={`/sales/${encodeURIComponent(x.saleId)}`} className="text-primary inline-flex min-h-12 items-center underline underline-offset-4">
                {x.receiptNumber}
              </Link>
              <span>{formatDate(x.date, i18n.language)}</span>
              <span>{t('honey.sales.quantity', { quantity: formatNumber(x.quantity, i18n.language, 3), item: x.item })}</span>
            </span>
            <span className="text-body-medium flex flex-wrap items-center gap-2 break-words">
              {x.buyer ? (
                x.channel === 'RESELLER' ? (
                  <>
                    <Badge variant="tertiary">{t('honey.sales.reseller')}</Badge>
                    <strong className="font-medium">{buyerText(x.buyer)}</strong>
                  </>
                ) : (
                  <span>{buyerText(x.buyer)}</span>
                )
              ) : (
                <span className="text-on-surface-variant">{t('sales.anonymous')}</span>
              )}
              {x.reversesReceiptNumber && <Badge variant="outline">{t('sales.list.reverses', { number: x.reversesReceiptNumber })}</Badge>}
              {x.reversedByReceiptNumber && <Badge variant="outline">{t('sales.list.reversedBy', { number: x.reversedByReceiptNumber })}</Badge>}
            </span>
          </li>
        ))}
      </ul>
    );
  }
  return <Section title={t('honey.sales.title')}>{body}</Section>;
}

/** Close or open again, delete while nothing was filled. */
function ActionsSection({ lot, offline }: { lot: HoneyLot; offline: Offline }) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const update = useUpdateHoneyLot(lot.id);
  const remove = useDeleteHoneyLot(lot.id);
  const [deleting, setDeleting] = useState(false);
  const off = { disabled: !offline.online, 'aria-describedby': offline.describedBy };
  return (
    <Section title={t('honey.actions.title')}>
      <p className="text-body-medium text-on-surface-variant">{t(lot.closed ? 'honey.actions.closedHint' : 'honey.actions.closeHint')}</p>
      <HoneyErrorText error={update.error ?? remove.error} />
      <div className="flex flex-wrap gap-2">
        <Button
          type="button"
          variant="outline"
          onClick={() => update.mutate({ closed: !lot.closed })}
          disabled={!offline.online || update.isPending}
          aria-describedby={offline.describedBy}
        >
          {lot.closed ? <LockOpen aria-hidden="true" /> : <Lock aria-hidden="true" />}
          {t(lot.closed ? 'honey.actions.reopen' : 'honey.actions.close')}
        </Button>
        {lot.fillings.length === 0 && (
          <Button type="button" variant="outline" onClick={() => setDeleting(true)} {...off}>
            <Trash2 aria-hidden="true" />
            {t('honey.actions.delete')}
          </Button>
        )}
      </div>
      <ConfirmDialog
        open={deleting}
        title={t('honey.actions.deleteTitle', { lot: lot.lotNumber })}
        text={t('honey.actions.deleteText')}
        confirm={t('action.delete')}
        offlineText={t('honey.offline')}
        busy={remove.isPending}
        onCancel={() => setDeleting(false)}
        onConfirm={() =>
          remove.mutate(undefined, {
            onSuccess: () => navigate('/honey', { replace: true }),
            onSettled: () => setDeleting(false),
          })
        }
      />
    </Section>
  );
}

function LotDetail() {
  const { t } = useTranslation();
  const { id = '' } = useParams();
  const lot = useHoneyLot(id);
  const offline = useOfflineReason({ text: t('honey.offline') });
  const { sales } = usePermissions();

  if (lot.isPending) return <Loading />;
  if (lot.isError) return <ErrorView error={lot.error} retry={() => void lot.refetch()} />;
  const l = lot.data;
  const title = t('honey.lot.number', { lot: l.lotNumber });
  return (
    <>
      <PageHeader
        title={title}
        crumbs={[{ label: t('honey.title'), to: '/honey' }, { label: title }]}
        subtitle={
          <span className="flex flex-wrap items-center gap-2 break-words">
            <span>{l.honeyType}</span>
            {l.closed && <Badge variant="outline">{t('honey.lot.closed')}</Badge>}
          </span>
        }
      />
      {offline.reason}
      <Conflicts lot={l} offline={offline} />
      <FillingsSection lot={l} offline={offline} />
      <DataSection key={l.updatedAt} lot={l} offline={offline} />
      <HarvestsSection lot={l} />
      <AttachmentsPanel target={{ kind: 'lot', id: l.id }} />
      <TraceSection lot={l} online={offline.online} />
      {sales && <SalesSection lot={l} online={offline.online} />}
      <ActionsSection lot={l} offline={offline} />
    </>
  );
}

export function LotDetailPage() {
  if (!usePermissions().write) return <ForbiddenPage />;
  return <LotDetail />;
}
