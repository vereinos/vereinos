// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/hive/hive-detail-page/quick-check-dialog.tsx, as a
// native <dialog> without photos; saved through lib/save.ts with an ID of
// its own.
import { Bug, ClipboardCheck, Trash2 } from 'lucide-react';
import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { Textarea } from '@vereinos/ui/components/textarea';
import { cn } from '@vereinos/ui/lib/utils';
import { useDeleteQuickCheck, useQuickChecks, useSubmit } from '@/api/hooks';
import { formatDateTime } from '@/lib/format';
import { createQuickCheckCommand } from '@/lib/save';
import { ADDITIONAL_OBSERVATIONS, MAX_QUICK_CHECK_NOTE, type QuickCheck, type QuickCheckTag, REMINDER_OBSERVATIONS } from '@/types';
import { ConfirmDialog } from './confirm-dialog';
import { Field } from './field';
import { Modal } from './modal';
import { useOfflineReason } from './offline-reason';
import { ErrorView, Loading, SaveError, statusOf } from './states';
import { VarroaCountDialog } from './varroa-count';

/** The label of a tag: the same as in the inspection form. */
export function tagLabelKey(tag: QuickCheckTag): string {
  return (ADDITIONAL_OBSERVATIONS as readonly string[]).includes(tag) ? `observation.additional.${tag}` : `observation.reminder.${tag}`;
}

function Chips({
  legend,
  tags,
  selected,
  onToggle,
}: {
  legend: string;
  tags: readonly QuickCheckTag[];
  selected: QuickCheckTag[];
  onToggle: (tag: QuickCheckTag) => void;
}) {
  const { t } = useTranslation();
  return (
    <fieldset className="flex flex-col gap-2">
      <legend className="text-title-small mb-2">{legend}</legend>
      <div className="flex flex-wrap gap-2">
        {tags.map((tag) => {
          const on = selected.includes(tag);
          return (
            <button
              key={tag}
              type="button"
              aria-pressed={on}
              onClick={() => onToggle(tag)}
              className={cn(
                'text-label-large min-h-12 rounded-small border px-4 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring',
                on ? 'border-secondary-container bg-secondary-container text-on-secondary-container' : 'border-outline text-on-surface-variant',
              )}
            >
              {t(tagLabelKey(tag))}
            </button>
          );
        })}
      </div>
    </fieldset>
  );
}

/**
 * A quick check of a hive: tags and a note, saved with one tap. Escape and
 * "Abbrechen" close it without saving.
 */
export function QuickCheckDialog({
  open,
  hiveId,
  apiaryId,
  hiveName,
  apiaryName,
  onClose,
  onSaved,
}: {
  open: boolean;
  hiveId: string;
  apiaryId: string;
  hiveName: string;
  /** Given in the round: without network the quick check waits in the offline queue. */
  apiaryName?: string;
  onClose: () => void;
  onSaved?: (queued: boolean) => void;
}) {
  const { t } = useTranslation();
  const titleId = useId();
  const offline = useOfflineReason({ queue: apiaryName !== undefined });
  const save = useSubmit();
  const [tags, setTags] = useState<QuickCheckTag[]>([]);
  const [note, setNote] = useState('');
  const [counting, setCounting] = useState(false);
  const trimmed = note.trim();
  const ready = tags.length > 0 || trimmed !== '';

  const close = () => {
    setTags([]);
    setNote('');
    save.reset();
    onClose();
  };
  const toggle = (tag: QuickCheckTag) => setTags((l) => (l.includes(tag) ? l.filter((x) => x !== tag) : [...l, tag]));
  const send = () => {
    const what = { hiveId, tags, note: trimmed };
    save.send(
      'quick-check',
      what,
      () => createQuickCheckCommand({ hiveId, apiaryId, date: new Date().toISOString(), tags, ...(trimmed ? { note: trimmed } : {}) }),
      {
        onSuccess: (r) => {
          close();
          onSaved?.(!!r.queued);
        },
      },
      apiaryName === undefined ? undefined : { hiveId, hiveName, apiaryName },
    );
  };

  return (
    <Modal open={open} labelledBy={titleId} onClose={close}>
      <form
        noValidate
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          if (ready) send();
        }}
      >
        <h2 id={titleId} className="text-headline-small">
          {t('quickCheck.title', { name: hiveName })}
        </h2>
        <p className="text-body-medium text-on-surface-variant">{t('quickCheck.hint')}</p>
        <Chips legend={t('observation.additionalTitle')} tags={ADDITIONAL_OBSERVATIONS} selected={tags} onToggle={toggle} />
        {/* Next to "Varroa vorhanden": how many, in a dialog of its own on top. */}
        <Button type="button" variant="outline" className="self-start" onClick={() => setCounting(true)}>
          <Bug aria-hidden="true" />
          {t('varroa.countMites')}
        </Button>
        <Chips legend={t('observation.reminderTitle')} tags={REMINDER_OBSERVATIONS} selected={tags} onToggle={toggle} />
        <Field label={t('quickCheck.note')}>
          <Textarea rows={3} maxLength={MAX_QUICK_CHECK_NOTE} value={note} onChange={(e) => setNote(e.target.value)} />
        </Field>
        <SaveError error={save.error} />
        {offline.reason}
        <div className="flex flex-wrap justify-end gap-2">
          <Button type="button" variant="ghost" onClick={close}>
            {t('action.cancel')}
          </Button>
          <Button type="submit" disabled={!ready || save.isPending || !offline.online} aria-describedby={offline.describedBy}>
            {t('action.save')}
          </Button>
        </div>
      </form>
      <VarroaCountDialog
        open={counting}
        hive={{ id: hiveId, name: hiveName, apiaryId }}
        apiaryName={apiaryName ?? ''}
        onClose={() => setCounting(false)}
      />
    </Modal>
  );
}

/** The button that opens the quick check of a hive. */
export function QuickCheckButton({
  hiveId,
  apiaryId,
  hiveName,
  apiaryName,
  onSaved,
}: {
  hiveId: string;
  apiaryId: string;
  hiveName: string;
  apiaryName?: string;
  onSaved?: (queued: boolean) => void;
}) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button type="button" variant="outline" onClick={() => setOpen(true)}>
        <ClipboardCheck aria-hidden="true" />
        {t('quickCheck.open')}
      </Button>
      <QuickCheckDialog
        open={open}
        hiveId={hiveId}
        apiaryId={apiaryId}
        hiveName={hiveName}
        apiaryName={apiaryName}
        onClose={() => setOpen(false)}
        onSaved={onSaved}
      />
    </>
  );
}

const SHOWN = 10;

/** The newest quick checks of a hive; deleting asks first (from EDITOR on). */
export function QuickChecks({ hiveId, canEdit }: { hiveId: string; canEdit: boolean }) {
  const { t, i18n } = useTranslation();
  const list = useQuickChecks(hiveId);
  const remove = useDeleteQuickCheck();
  const [deleting, setDeleting] = useState<QuickCheck | null>(null);
  const close = () => {
    remove.reset();
    setDeleting(null);
  };
  return (
    <section className="flex flex-col gap-3" aria-labelledby="quick-checks-title">
      <h2 id="quick-checks-title" className="text-title-large">
        {t('quickCheck.listTitle')}
      </h2>
      {list.isPending ? (
        <Loading />
      ) : list.isError && statusOf(list.error) === 0 ? (
        <p className="text-body-large text-on-surface-variant">{t('quickCheck.offline')}</p>
      ) : list.isError ? (
        <ErrorView error={list.error} retry={() => void list.refetch()} />
      ) : list.data.length === 0 ? (
        <p className="text-body-large text-on-surface-variant">{t('quickCheck.empty')}</p>
      ) : (
        <ul className="divide-outline-variant bg-surface-container-low flex flex-col divide-y rounded-large">
          {list.data.slice(0, SHOWN).map((q) => {
            const when = formatDateTime(q.date, i18n.language);
            return (
              <li key={q.id} className="flex flex-wrap items-start justify-between gap-2 px-4 py-3">
                <div className="flex min-w-0 flex-col gap-1">
                  <span className="text-body-large">{when}</span>
                  {q.createdByUserName && (
                    <span className="text-body-small text-on-surface-variant">{t('quickCheck.by', { name: q.createdByUserName })}</span>
                  )}
                  {q.tags.length > 0 && (
                    <ul className="flex flex-wrap gap-1" aria-label={t('quickCheck.tags')}>
                      {q.tags.map((tag) => (
                        <li key={tag}>
                          <Badge variant="secondary">{t(tagLabelKey(tag))}</Badge>
                        </li>
                      ))}
                    </ul>
                  )}
                  {q.note && <p className="text-body-medium break-words whitespace-pre-wrap">{q.note}</p>}
                </div>
                {canEdit && (
                  <Button type="button" variant="ghost" size="icon" aria-label={t('quickCheck.deleteNamed', { date: when })} onClick={() => setDeleting(q)}>
                    <Trash2 aria-hidden="true" />
                  </Button>
                )}
              </li>
            );
          })}
        </ul>
      )}
      {canEdit && (
        <ConfirmDialog
          open={!!deleting}
          title={deleting ? t('quickCheck.deleteTitle', { date: formatDateTime(deleting.date, i18n.language) }) : ''}
          text={t('quickCheck.deleteText')}
          confirm={t('action.delete')}
          busy={remove.isPending}
          onCancel={close}
          onConfirm={() => deleting && remove.mutate(deleting.id, { onSuccess: close })}
        >
          {!!remove.error && (
            <div className="mb-4">
              <SaveError error={remove.error} />
            </div>
          )}
        </ConfirmDialog>
      )}
    </section>
  );
}
