// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/inspection/inspection-detail-page.tsx and
// components (inspection-header.tsx, observations-card.tsx, notes-card.tsx,
// actions-card.tsx); the actions only to read, without weather, photos and
// audio. Deleting keeps the boxes (no revertFrames).
import { Pencil, Trash2 } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate, useParams } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { useApiary, useDeleteInspection, useHive, useInspection } from '@/api/hooks';
import { InspectionStatusBadge } from '@/components/badges';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { PageHeader } from '@/components/page';
import { ScoreList } from '@/components/score';
import { ErrorView, Loading, MutationError } from '@/components/states';
import { formatDateTime, formatNumber } from '@/lib/format';
import { useOnline } from '@/lib/online';
import { usePermissions } from '@/lib/permissions';
import { type Action, FLAGS, FRAME_COUNTS, type Observations, RATINGS } from '@/types';

const NUMBERS = [...RATINGS, 'queenCells', 'totalFrames', ...FRAME_COUNTS] as const;

function ObservationList({ o }: { o: Observations }) {
  const { t, i18n } = useTranslation();
  const rows: [string, string][] = [];
  for (const f of FLAGS) {
    if (o[f] !== null) rows.push([t(`observation.${f}`), t(o[f] ? 'observation.yes' : 'observation.no')]);
  }
  for (const n of NUMBERS) {
    const v = o[n];
    if (v !== null) rows.push([t(`observation.${n}`), formatNumber(v, i18n.language)]);
  }
  if (o.broodPattern) rows.push([t('observation.broodPattern'), t(`observation.broodPatterns.${o.broodPattern}`)]);
  const additional = o.additionalObservations ?? [];
  const reminders = o.reminderObservations ?? [];
  if (rows.length === 0 && additional.length === 0 && reminders.length === 0) {
    return <p className="text-body-large text-on-surface-variant">{t('observation.none')}</p>;
  }
  return (
    <div className="flex flex-col gap-3">
      {rows.length > 0 && (
        <dl className="medium:grid-cols-3 grid grid-cols-2 gap-3">
          {rows.map(([label, value]) => (
            <div key={label}>
              <dt className="text-label-medium text-on-surface-variant">{label}</dt>
              <dd className="text-body-large">{value}</dd>
            </div>
          ))}
        </dl>
      )}
      {additional.length > 0 && (
        <p className="text-body-large">
          <span className="text-label-medium text-on-surface-variant block">{t('observation.additionalTitle')}</span>
          {additional.map((a) => t(`observation.additional.${a}`)).join(', ')}
        </p>
      )}
      {reminders.length > 0 && (
        <p className="text-body-large">
          <span className="text-label-medium text-on-surface-variant block">{t('observation.reminderTitle')}</span>
          {reminders.map((r) => t(`observation.reminder.${r}`)).join(', ')}
        </p>
      )}
    </div>
  );
}

/** A short line about an action; its details stay in the server's words only where they are names. */
function actionSummary(a: Action, t: (key: string, o?: Record<string, unknown>) => string, lang: string): string {
  const d = a.details ?? { type: a.type };
  const num = (v: unknown) => (typeof v === 'number' ? formatNumber(v, lang, 2) : '');
  switch (a.type) {
    case 'FEEDING':
      return t('actionSummary.feeding', { amount: num(d.amount), unit: d.unit ?? '', feed: d.feedType ?? '' });
    case 'FRAME':
      return t('actionSummary.frames', { count: typeof d.quantity === 'number' ? d.quantity : 0 });
    case 'NOTE':
      return typeof d.content === 'string' ? d.content : '';
    case 'STATUS_CHANGE':
      return typeof d.toStatus === 'string' ? t(`hiveStatus.${d.toStatus}`) : '';
    default:
      return '';
  }
}

function ActionList({ actions }: { actions: Action[] }) {
  const { t, i18n } = useTranslation();
  if (actions.length === 0) return <p className="text-body-large text-on-surface-variant">{t('actionList.empty')}</p>;
  return (
    <ul className="flex flex-col gap-2">
      {actions.map((a) => {
        const summary = actionSummary(a, t, i18n.language);
        return (
          <li key={a.id} className="bg-surface-container-low rounded-medium px-4 py-3">
            <p className="text-title-small">{t([`actionType.${a.type}`, 'actionType.OTHER'])}</p>
            {summary && <p className="text-body-medium">{summary}</p>}
            {a.notes && a.notes !== summary && (
              <p className="text-body-medium text-on-surface-variant whitespace-pre-wrap">{a.notes}</p>
            )}
          </li>
        );
      })}
    </ul>
  );
}

export function InspectionDetailPage() {
  const { t, i18n } = useTranslation();
  const { id = '' } = useParams();
  const navigate = useNavigate();
  const online = useOnline();
  const inspection = useInspection(id);
  const hive = useHive(inspection.data?.hiveId);
  const apiary = useApiary(hive.data?.apiaryId);
  const remove = useDeleteInspection(id);
  const { editHives } = usePermissions();
  const [confirming, setConfirming] = useState(false);

  if (inspection.isPending) return <Loading />;
  if (inspection.isError) return <ErrorView error={inspection.error} retry={() => void inspection.refetch()} />;
  const ins = inspection.data;
  const h = hive.data;
  const a = apiary.data;
  const when = formatDateTime(ins.date, i18n.language, ins.isAllDay);
  const canEdit = editHives(a?.role);

  return (
    <>
      <PageHeader
        title={t('inspection.detailTitle', { date: when })}
        crumbs={[
          { label: a?.name ?? t('nav.apiary'), to: h ? `/apiaries/${h.apiaryId}` : '/apiaries' },
          { label: h?.name ?? t('nav.hive'), to: `/hives/${ins.hiveId}` },
          { label: when },
        ]}
        subtitle={
          <span className="flex flex-wrap items-center gap-2">
            <InspectionStatusBadge status={ins.status} />
            {ins.createdByUserName && <span>{t('inspection.by', { name: ins.createdByUserName })}</span>}
          </span>
        }
        actions={
          canEdit && (
            <>
              <Button asChild variant="outline">
                <Link to={`/inspections/${ins.id}/edit`}>
                  <Pencil aria-hidden="true" />
                  {t('action.edit')}
                </Link>
              </Button>
              <Button variant="outline" onClick={() => setConfirming(true)} disabled={!online}>
                <Trash2 aria-hidden="true" />
                {t('action.delete')}
              </Button>
            </>
          )
        }
      />
      <MutationError error={remove.error} />

      {ins.score && <ScoreList score={ins.score} title={t('score.inspectionTitle')} />}

      <section className="flex flex-col gap-3" aria-labelledby="obs-title">
        <h2 id="obs-title" className="text-title-large">
          {t('observation.title')}
        </h2>
        <ObservationList o={ins.observations} />
      </section>

      <section className="flex flex-col gap-3" aria-labelledby="notes-title">
        <h2 id="notes-title" className="text-title-large">
          {t('inspection.field.notes')}
        </h2>
        <p className="text-body-large whitespace-pre-wrap">{ins.notes || t('inspection.noNotes')}</p>
      </section>

      <section className="flex flex-col gap-3" aria-labelledby="actions-title">
        <h2 id="actions-title" className="text-title-large">
          {t('actionList.title')}
        </h2>
        <ActionList actions={ins.actions} />
      </section>

      {canEdit && (
        <ConfirmDialog
          open={confirming}
          title={t('inspection.deleteTitle')}
          text={t('inspection.deleteText', { date: when })}
          confirm={t('action.delete')}
          busy={remove.isPending}
          disabled={!online}
          onCancel={() => setConfirming(false)}
          onConfirm={() =>
            remove.mutate(undefined, {
              onSuccess: () => navigate(`/hives/${ins.hiveId}`, { replace: true }),
              onSettled: () => setConfirming(false),
            })
          }
        />
      )}
    </>
  );
}
