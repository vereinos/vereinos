// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/round/round-page.tsx, without honeycomb strip,
// summary sheet, comb photo and dictation. A wizard: per hive "Speichern
// und weiter" and "Jetzt nicht", in the head "Später" to leave the round.
import { Check, ChevronLeft, ChevronRight } from 'lucide-react';
import { useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate, useParams } from 'react-router';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { useApiary, useRound, useSubmit } from '@/api/hooks';
import { Modal } from '@/components/modal';
import { useOfflineReason } from '@/components/offline-reason';
import { PageHeader } from '@/components/page';
import { QueenHint } from '@/components/queen';
import { QuickCheckButton } from '@/components/quick-check';
import { ErrorView, ForbiddenPage, Loading, SaveError } from '@/components/states';
import { formatDate, formatDateTime } from '@/lib/format';
import { usePermissions } from '@/lib/permissions';
import { createInspectionCommand, updateInspectionCommand } from '@/lib/save';
import { useTitle } from '@/lib/title';
import type { Round as RoundData, RoundHive } from '@/types';
import { FindingTile, FrameStepper } from './round-controls';
import {
  clampFrames,
  type DraftChange,
  initialDraft,
  MAX_FRAMES,
  nextFinding,
  nextOpenIndex,
  type RoundDraft,
  sameDraft,
  toObservations,
} from './round-state';

export function RoundPage() {
  const { t } = useTranslation();
  const { id = '' } = useParams();
  const apiary = useApiary(id);
  const round = useRound(id);
  const { editHives } = usePermissions();

  for (const q of [apiary, round]) {
    if (q.isPending) return <Loading />;
    // A failed reload after saving keeps the round as it is.
    if (q.isError && q.data === undefined) return <ErrorView error={q.error} retry={() => void q.refetch()} />;
  }
  if (!editHives(apiary.data!.role)) return <ForbiddenPage />;
  const data = round.data!;
  if (data.hives.length === 0) {
    return (
      <>
        <PageHeader
          title={t('round.title', { name: data.apiary.name })}
          crumbs={[{ label: data.apiary.name, to: `/apiaries/${data.apiary.id}` }, { label: t('round.crumb') }]}
        />
        <p className="text-body-large text-on-surface-variant">{t('round.empty')}</p>
        <Button asChild variant="outline" className="self-start">
          <Link to={`/apiaries/${data.apiary.id}`}>{t('round.back')}</Link>
        </Button>
      </>
    );
  }
  // Keyed: another apiary starts a fresh round.
  return <Round key={data.apiary.id} round={data} />;
}

function Finished({ apiaryId, done, total, startedAt }: { apiaryId: string; done: number; total: number; startedAt: number }) {
  const { t } = useTranslation();
  const heading = useRef<HTMLHeadingElement>(null);
  const [minutes] = useState(() => Math.max(1, Math.round((Date.now() - startedAt) / 60_000)));
  useTitle(t('round.finished'));
  useEffect(() => heading.current?.focus(), []);
  return (
    <section className="flex flex-col items-start gap-4" aria-labelledby="round-finished">
      <span className="bg-primary-container text-on-primary-container flex size-16 items-center justify-center rounded-full">
        <Check className="size-8" aria-hidden="true" />
      </span>
      <h1 id="round-finished" ref={heading} tabIndex={-1} className="text-headline-small focus-visible:outline-none">
        {t('round.finished')}
      </h1>
      <p className="text-body-large">{t('round.finishedText', { done, total, count: minutes })}</p>
      <Button asChild>
        <Link to={`/apiaries/${apiaryId}`}>{t('round.back')}</Link>
      </Button>
    </section>
  );
}

function Round({ round }: { round: RoundData }) {
  const { t, i18n } = useTranslation();
  const navigate = useNavigate();
  // Without network the offline queue keeps what is saved (lib/queue.ts).
  const offline = useOfflineReason({ queue: true });
  const save = useSubmit();
  const { hives, apiary } = round;
  const [startedAt] = useState(() => Date.now());
  const [current, setCurrent] = useState(() => Math.max(0, hives.findIndex((h) => !h.doneInspectionId)));
  const [drafts, setDrafts] = useState<Record<string, RoundDraft>>({});
  // Inspections this round stored, so saving a hive again changes the same one.
  const [saved, setSaved] = useState<Record<string, string>>({});
  // What was saved per hive: "Später" asks only about changes after that.
  const [savedDrafts, setSavedDrafts] = useState<Record<string, RoundDraft>>({});
  const [skipped, setSkipped] = useState<Set<string>>(() => new Set());
  const [finished, setFinished] = useState(false);
  const [leaving, setLeaving] = useState(false);
  const [announcement, setAnnouncement] = useState('');
  const nameRef = useRef<HTMLHeadingElement>(null);
  const first = useRef(true);
  const leaveTitle = useId();

  const hive = hives[Math.min(current, hives.length - 1)]!;
  const initial = initialDraft(hive.last);
  const draft = drafts[hive.id] ?? initial;
  const doneEarlier = !!hive.doneInspectionId && !saved[hive.id];
  const isDone = (h: RoundHive) => !!saved[h.id] || !!h.doneInspectionId;
  const doneCount = hives.filter(isDone).length;
  const dirty = !doneEarlier && !sameDraft(draft, savedDrafts[hive.id] ?? initial);

  useEffect(() => {
    if (first.current) {
      first.current = false;
      return;
    }
    nameRef.current?.focus();
  }, [current]);

  // Functional, so quick taps in a row (gloves) all count.
  const update = (change: DraftChange) =>
    setDrafts((prev) => {
      const d = prev[hive.id] ?? initialDraft(hive.last);
      return { ...prev, [hive.id]: { ...d, ...change(d) } };
    });

  /** On to the next hive that is neither done nor skipped; at the end the round is finished. */
  const advance = (closed: (h: RoundHive) => boolean) => {
    const next = nextOpenIndex(hives, current, (h) => closed(h) || isDone(h) || skipped.has(h.id));
    save.reset();
    if (next === null) setFinished(true);
    else setCurrent(next);
  };

  const finishHive = () => {
    const target = hive;
    const observations = toObservations(draft);
    // A planned inspection of today is completed, also one later today that is not due yet.
    const existing = saved[target.id] ?? target.openInspectionId;
    // Completing the plan must not overwrite one completed or cancelled elsewhere; the round's own inspection may change.
    const ifOpen = saved[target.id] ? undefined : true;
    const date = new Date().toISOString();
    const fields = { date, isAllDay: false, status: 'COMPLETED' as const, observations };
    const build = existing
      ? () => updateInspectionCommand(existing, fields, undefined, { ifOpen })
      : () => createInspectionCommand({ hiveId: target.id, ...fields });
    // The same input tries again with the same command; date is left out, it changes every time.
    save.send(
      target.id,
      { existing, observations },
      build,
      {
        onSuccess: (r) => {
          setSaved((prev) => ({ ...prev, [target.id]: existing ?? r.id }));
          setSavedDrafts((prev) => ({ ...prev, [target.id]: draft }));
          setAnnouncement(t(r.queued ? 'round.savedOffline' : 'round.saved', { name: target.name }));
          advance((h) => h.id === target.id);
        },
      },
      { hiveId: target.id, hiveName: target.name, apiaryName: apiary.name },
    );
  };

  const skip = () => {
    setSkipped((prev) => new Set(prev).add(hive.id));
    setAnnouncement('');
    advance((h) => h.id === hive.id);
  };

  const leave = () => navigate(`/apiaries/${apiary.id}`);

  if (finished) return <Finished apiaryId={apiary.id} done={doneCount} total={hives.length} startedAt={startedAt} />;

  const go = (index: number) => {
    save.reset();
    setCurrent(index);
  };

  return (
    <>
      <PageHeader
        title={t('round.title', { name: apiary.name })}
        crumbs={[{ label: apiary.name, to: `/apiaries/${apiary.id}` }, { label: t('round.crumb') }]}
        actions={
          <Button type="button" variant="outline" onClick={() => (dirty ? setLeaving(true) : leave())}>
            {t('round.later')}
          </Button>
        }
      />
      {round.offlineAt && (
        <p className="text-body-medium text-on-surface-variant">
          {t('offline.snapshot', { time: formatDateTime(round.offlineAt, i18n.language) })}
        </p>
      )}
      <p role="status" className="text-title-medium">
        {t('round.progress', { current: current + 1, total: hives.length, done: doneCount })}
        {announcement && <span className="text-body-medium text-on-surface-variant block">{announcement}</span>}
      </p>

      <div className="bg-surface-container-low flex items-center gap-2 rounded-large p-2">
        <Button type="button" variant="ghost" size="icon" aria-label={t('round.previous')} disabled={current === 0} onClick={() => go(current - 1)}>
          <ChevronLeft aria-hidden="true" />
        </Button>
        <div className="flex min-w-0 grow flex-col gap-1">
          <h2 ref={nameRef} tabIndex={-1} className="text-title-large truncate focus-visible:outline-none">
            {hive.name}
          </h2>
          <span className="flex flex-wrap gap-2">
            {isDone(hive) && <Badge variant="default">{t('round.done')}</Badge>}
            {!isDone(hive) && hive.status === 'warn' && <Badge variant="destructive">{t('round.due')}</Badge>}
          </span>
        </div>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          aria-label={t('round.next')}
          disabled={current === hives.length - 1}
          onClick={() => go(current + 1)}
        >
          <ChevronRight aria-hidden="true" />
        </Button>
      </div>

      {doneEarlier ? (
        <section className="bg-surface-container-low flex flex-col items-start gap-3 rounded-large p-4" aria-label={hive.name}>
          <p className="text-body-large">{t('round.doneEarlier')}</p>
          <Link
            to={`/inspections/${hive.doneInspectionId}`}
            className="text-primary inline-flex min-h-12 items-center underline-offset-4 hover:underline"
          >
            {t('round.openInspection')}
          </Link>
        </section>
      ) : (
        <>
          {hive.last && (
            <p className="text-body-medium text-on-surface-variant">
              {t('round.prefilled', { date: formatDate(hive.last.date, i18n.language) })}
            </p>
          )}
          <QueenHint queen={hive.activeQueen} />
          <div className="grid grid-cols-2 gap-2">
            <FindingTile finding="queenSeen" value={draft.queenSeen} onToggle={() => update((d) => ({ queenSeen: !d.queenSeen }))} />
            <FindingTile finding="eggs" value={draft.eggs} onToggle={() => update((d) => ({ eggs: nextFinding(d.eggs) }))} />
            <FindingTile
              finding="swarmCells"
              value={draft.queenCells}
              alarm
              onToggle={() => update((d) => ({ queenCells: nextFinding(d.queenCells) }))}
            />
            <FindingTile finding="calm" value={draft.calm} onToggle={() => update((d) => ({ calm: !d.calm }))} />
          </div>
          <div className="flex flex-col gap-2">
            <FrameStepper
              label={t('round.frames.brood')}
              value={draft.broodFrames}
              max={MAX_FRAMES}
              onChange={(delta) => update((d) => ({ broodFrames: clampFrames(d.broodFrames + delta) }))}
            />
            <FrameStepper
              label={t('round.frames.stores')}
              value={draft.storesFrames}
              max={MAX_FRAMES}
              onChange={(delta) => update((d) => ({ storesFrames: clampFrames(d.storesFrames + delta) }))}
            />
          </div>
        </>
      )}

      <div className="flex flex-wrap gap-2">
        <QuickCheckButton
          hiveId={hive.id}
          apiaryId={apiary.id}
          hiveName={hive.name}
          apiaryName={apiary.name}
          onSaved={(queued) => queued && setAnnouncement(t('round.quickCheckOffline', { name: hive.name }))}
        />
      </div>

      <SaveError error={save.error} />
      {!doneEarlier && offline.reason}
      <div className="flex flex-wrap gap-2">
        {doneEarlier ? (
          <Button type="button" onClick={() => advance((h) => h.id === hive.id)}>
            {t('round.continue')}
          </Button>
        ) : (
          <>
            <Button type="button" onClick={finishHive} disabled={save.isPending || !offline.online} aria-describedby={offline.describedBy}>
              {t('round.saveNext')}
            </Button>
            <Button type="button" variant="outline" onClick={skip}>
              {t('round.notNow')}
            </Button>
          </>
        )}
      </div>

      <Modal open={leaving} labelledBy={leaveTitle} onClose={() => setLeaving(false)}>
        <h2 id={leaveTitle} className="text-headline-small mb-4">
          {t('round.leaveTitle')}
        </h2>
        <p className="text-body-medium text-on-surface-variant mb-6">{t('round.leaveText', { name: hive.name })}</p>
        <div className="flex flex-wrap justify-end gap-2">
          <Button type="button" variant="ghost" onClick={() => setLeaving(false)} data-autofocus>
            {t('action.cancel')}
          </Button>
          <Button type="button" variant="destructive" onClick={leave}>
            {t('round.leave')}
          </Button>
        </div>
      </Modal>
    </>
  );
}
